package io.github.henrygoodman.allocation.adapters.memory;

import io.github.henrygoodman.allocation.domain.Batch;
import io.github.henrygoodman.allocation.domain.DuplicateBatch;
import io.github.henrygoodman.allocation.domain.Product;
import io.github.henrygoodman.allocation.service.ConcurrencyConflict;
import io.github.henrygoodman.allocation.service.ProductRepository;
import io.github.henrygoodman.allocation.service.UnitOfWork;
import io.github.henrygoodman.allocation.service.UnitOfWorkFactory;
import io.github.henrygoodman.allocation.service.Views;
import java.util.Comparator;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.stream.Stream;

/** In-memory adapter: the book's fakes, used by the unit tests and runnable with STORE=memory. */
public final class InMemoryStore implements UnitOfWorkFactory, Views {
    private final Map<String, Product> products = new HashMap<>();

    @Override
    public UnitOfWork begin() {
        return new InMemoryUnitOfWork();
    }

    // Views: same results as the SQL in JdbcViews, computed from the stored aggregates.

    @Override
    public List<ProductView> products() {
        synchronized (products) {
            return products.values().stream()
                    .map(p -> new ProductView(p.sku(), available(p, false), available(p, true)))
                    .sorted(Comparator.comparing(ProductView::sku))
                    .toList();
        }
    }

    @Override
    public List<BatchView> batches() {
        synchronized (products) {
            return storedBatches()
                    .map(b -> new BatchView(b.reference(), b.sku(), b.purchasedQuantity(), b.availableQuantity(), b.eta()))
                    .sorted(Comparator.comparing(BatchView::sku)
                            .thenComparing(BatchView::eta, Comparator.nullsFirst(Comparator.naturalOrder())))
                    .toList();
        }
    }

    @Override
    public List<AllocationView> allocations() {
        synchronized (products) {
            return storedBatches()
                    .flatMap(b -> b.allocations().stream()
                            .map(l -> new AllocationView(l.orderid(), l.sku(), l.qty(), b.reference())))
                    .sorted(Comparator.comparing(AllocationView::orderid).thenComparing(AllocationView::sku))
                    .toList();
        }
    }

    private Stream<Batch> storedBatches() {
        return products.values().stream().flatMap(p -> p.batches().stream());
    }

    private static long available(Product product, boolean incoming) {
        return product.batches().stream()
                .filter(b -> (b.eta() != null) == incoming)
                .mapToLong(Batch::availableQuantity)
                .sum();
    }

    private record Tracked(Integer loadedVersion, Product product) {}

    private final class InMemoryUnitOfWork implements UnitOfWork, ProductRepository {
        private final Map<String, Tracked> seen = new HashMap<>();

        @Override
        public ProductRepository products() {
            return this;
        }

        @Override
        public Optional<Product> get(String sku) {
            Tracked tracked = seen.get(sku);
            if (tracked == null) {
                Product stored;
                synchronized (products) {
                    stored = products.get(sku);
                }
                if (stored == null) {
                    return Optional.empty();
                }
                tracked = new Tracked(stored.versionNumber(), stored.copy());
                seen.put(sku, tracked);
            }
            return Optional.of(tracked.product());
        }

        @Override
        public void add(Product product) {
            seen.put(product.sku(), new Tracked(null, product));
        }

        @Override
        public void commit() {
            synchronized (products) {
                // Check every product first so a conflict leaves the store untouched (all or nothing).
                seen.forEach((sku, tracked) -> {
                    Product current = products.get(sku);
                    Integer currentVersion = current == null ? null : current.versionNumber();
                    if (!java.util.Objects.equals(currentVersion, tracked.loadedVersion())) {
                        throw new ConcurrencyConflict(sku);
                    }
                    // Like the UNIQUE constraint in Postgres: no other SKU may have the same reference.
                    for (Batch batch : tracked.product().batches()) {
                        if (storedBatches().anyMatch(
                                b -> b.reference().equals(batch.reference()) && !b.sku().equals(sku))) {
                            throw new DuplicateBatch(batch.reference());
                        }
                    }
                });
                seen.forEach((sku, tracked) -> products.put(sku, tracked.product().copy()));
            }
            seen.clear();
        }

        @Override
        public void close() {
            seen.clear(); // rollback: forget uncommitted changes
        }
    }
}
