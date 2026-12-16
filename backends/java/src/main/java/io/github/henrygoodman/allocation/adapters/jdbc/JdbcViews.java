package io.github.henrygoodman.allocation.adapters.jdbc;

import io.github.henrygoodman.allocation.service.StoreException;
import io.github.henrygoodman.allocation.service.Views;
import java.sql.Connection;
import java.sql.PreparedStatement;
import java.sql.ResultSet;
import java.sql.SQLException;
import java.time.LocalDate;
import java.util.ArrayList;
import java.util.List;
import javax.sql.DataSource;

/** Read side: one SELECT per view, straight from the pool. No unit of work, no aggregates. */
public final class JdbcViews implements Views {
    private final DataSource dataSource;

    public JdbcViews(DataSource dataSource) {
        this.dataSource = dataSource;
    }

    @Override
    public List<ProductView> products() {
        return query("""
                SELECT p.sku,
                       COALESCE(SUM(b.available) FILTER (WHERE b.eta IS NULL), 0)::bigint,
                       COALESCE(SUM(b.available) FILTER (WHERE b.eta IS NOT NULL), 0)::bigint
                FROM products p
                LEFT JOIN (SELECT b.sku, b.eta, b.purchased_quantity - COALESCE(SUM(a.qty), 0) AS available
                           FROM batches b LEFT JOIN allocations a ON a.batch_id = b.id
                           GROUP BY b.id) b ON b.sku = p.sku
                GROUP BY p.sku ORDER BY p.sku
                """, rs -> new ProductView(rs.getString(1), rs.getLong(2), rs.getLong(3)));
    }

    @Override
    public List<BatchView> batches() {
        return query("""
                SELECT b.reference, b.sku, b.purchased_quantity,
                       (b.purchased_quantity - COALESCE(SUM(a.qty), 0))::bigint, b.eta
                FROM batches b LEFT JOIN allocations a ON a.batch_id = b.id
                GROUP BY b.id ORDER BY b.sku, b.eta NULLS FIRST, b.id
                """, rs -> new BatchView(rs.getString(1), rs.getString(2), rs.getLong(3), rs.getLong(4),
                        rs.getObject(5, LocalDate.class)));
    }

    @Override
    public List<AllocationView> allocations() {
        return query("""
                SELECT a.orderid, a.sku, a.qty, b.reference
                FROM allocations a JOIN batches b ON b.id = a.batch_id
                ORDER BY a.orderid, a.sku, b.id
                """, rs -> new AllocationView(rs.getString(1), rs.getString(2), rs.getLong(3), rs.getString(4)));
    }

    @FunctionalInterface
    private interface RowMapper<T> {
        T map(ResultSet rs) throws SQLException;
    }

    private <T> List<T> query(String sql, RowMapper<T> mapper) {
        try (Connection connection = dataSource.getConnection();
                PreparedStatement st = connection.prepareStatement(sql);
                ResultSet rs = st.executeQuery()) {
            List<T> rows = new ArrayList<>();
            while (rs.next()) {
                rows.add(mapper.map(rs));
            }
            return rows;
        } catch (SQLException e) {
            throw new StoreException("query failed", e);
        }
    }
}
