package io.github.henrygoodman.allocation.adapters.jdbc;

import io.github.henrygoodman.allocation.domain.Batch;
import io.github.henrygoodman.allocation.domain.DuplicateBatch;
import io.github.henrygoodman.allocation.domain.OrderLine;
import io.github.henrygoodman.allocation.domain.Product;
import io.github.henrygoodman.allocation.service.ConcurrencyConflict;
import io.github.henrygoodman.allocation.service.ProductRepository;
import io.github.henrygoodman.allocation.service.StoreException;
import java.sql.Connection;
import java.sql.Date;
import java.sql.PreparedStatement;
import java.sql.ResultSet;
import java.sql.SQLException;
import java.util.ArrayList;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.Optional;

/** Hand-written SQL over plain JDBC. Tracks every product it hands out; the unit of work saves them. */
final class JdbcProductRepository implements ProductRepository {
    private record Tracked(Integer loadedVersion, Product product) {}

    private final Connection connection;
    private final Map<String, Tracked> seen = new HashMap<>();

    JdbcProductRepository(Connection connection) {
        this.connection = connection;
    }

    @Override
    public Optional<Product> get(String sku) {
        Tracked tracked = seen.get(sku);
        if (tracked == null) {
            Optional<Product> loaded = load(sku);
            if (loaded.isEmpty()) {
                return Optional.empty();
            }
            tracked = new Tracked(loaded.get().versionNumber(), loaded.get());
            seen.put(sku, tracked);
        }
        return Optional.of(tracked.product());
    }

    @Override
    public void add(Product product) {
        seen.put(product.sku(), new Tracked(null, product));
    }

    private Optional<Product> load(String sku) {
        try {
            Integer version = null;
            try (PreparedStatement st = connection.prepareStatement(
                    "SELECT version_number FROM products WHERE sku = ?")) {
                st.setString(1, sku);
                try (ResultSet rs = st.executeQuery()) {
                    if (rs.next()) {
                        version = rs.getInt(1);
                    }
                }
            }
            if (version == null) {
                return Optional.empty();
            }

            Map<String, List<OrderLine>> lines = new HashMap<>();
            try (PreparedStatement st = connection.prepareStatement(
                    "SELECT b.reference, a.orderid, a.qty FROM allocations a "
                            + "JOIN batches b ON b.id = a.batch_id WHERE b.sku = ?")) {
                st.setString(1, sku);
                try (ResultSet rs = st.executeQuery()) {
                    while (rs.next()) {
                        lines.computeIfAbsent(rs.getString(1), k -> new ArrayList<>())
                                .add(new OrderLine(rs.getString(2), sku, rs.getInt(3)));
                    }
                }
            }

            List<Batch> batches = new ArrayList<>();
            try (PreparedStatement st = connection.prepareStatement(
                    "SELECT reference, purchased_quantity, eta FROM batches WHERE sku = ? ORDER BY id")) {
                st.setString(1, sku);
                try (ResultSet rs = st.executeQuery()) {
                    while (rs.next()) {
                        String ref = rs.getString(1);
                        Date eta = rs.getDate(3);
                        batches.add(Batch.restore(ref, sku, rs.getInt(2),
                                eta == null ? null : eta.toLocalDate(), lines.getOrDefault(ref, List.of())));
                    }
                }
            }
            return Optional.of(new Product(sku, batches, version));
        } catch (SQLException e) {
            throw new StoreException("could not load product " + sku, e);
        }
    }

    void saveAll() throws SQLException {
        for (Tracked tracked : seen.values()) {
            save(tracked);
        }
    }

    private void save(Tracked tracked) throws SQLException {
        Product p = tracked.product();
        int saved;
        if (tracked.loadedVersion() == null) {
            try (PreparedStatement st = connection.prepareStatement(
                    "INSERT INTO products (sku, version_number) VALUES (?, ?) ON CONFLICT DO NOTHING")) {
                st.setString(1, p.sku());
                st.setInt(2, p.versionNumber());
                saved = st.executeUpdate();
            }
        } else {
            // Optimistic concurrency: only succeeds if nobody committed a change since we loaded it.
            try (PreparedStatement st = connection.prepareStatement(
                    "UPDATE products SET version_number = ? WHERE sku = ? AND version_number = ?")) {
                st.setInt(1, p.versionNumber());
                st.setString(2, p.sku());
                st.setInt(3, tracked.loadedVersion());
                saved = st.executeUpdate();
            }
        }
        if (saved == 0) {
            throw new ConcurrencyConflict(p.sku());
        }

        for (Batch batch : p.batches()) {
            int batchId;
            try (PreparedStatement st = connection.prepareStatement(
                    "INSERT INTO batches (reference, sku, purchased_quantity, eta) VALUES (?, ?, ?, ?) "
                            + "ON CONFLICT (reference) DO UPDATE SET purchased_quantity = EXCLUDED.purchased_quantity, "
                            + "eta = EXCLUDED.eta WHERE batches.sku = EXCLUDED.sku RETURNING id")) {
                st.setString(1, batch.reference());
                st.setString(2, batch.sku());
                st.setInt(3, batch.purchasedQuantity());
                st.setObject(4, batch.eta());
                try (ResultSet rs = st.executeQuery()) {
                    if (!rs.next()) {
                        throw new DuplicateBatch(batch.reference()); // it belongs to another sku
                    }
                    batchId = rs.getInt(1);
                }
            }
            try (PreparedStatement st = connection.prepareStatement("DELETE FROM allocations WHERE batch_id = ?")) {
                st.setInt(1, batchId);
                st.executeUpdate();
            }
            try (PreparedStatement st = connection.prepareStatement(
                    "INSERT INTO allocations (batch_id, orderid, sku, qty) VALUES (?, ?, ?, ?)")) {
                for (OrderLine line : batch.allocations()) {
                    st.setInt(1, batchId);
                    st.setString(2, line.orderid());
                    st.setString(3, line.sku());
                    st.setInt(4, line.qty());
                    st.addBatch();
                }
                st.executeBatch();
            }
        }
    }
}
