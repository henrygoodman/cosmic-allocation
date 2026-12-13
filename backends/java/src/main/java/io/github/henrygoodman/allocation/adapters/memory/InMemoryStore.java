package io.github.henrygoodman.allocation.adapters.memory;

import io.github.henrygoodman.allocation.domain.Product;
import io.github.henrygoodman.allocation.service.ConcurrencyConflict;
import io.github.henrygoodman.allocation.service.ProductRepository;
import io.github.henrygoodman.allocation.service.UnitOfWork;
import io.github.henrygoodman.allocation.service.UnitOfWorkFactory;
import java.util.HashMap;
import java.util.Map;
import java.util.Optional;

/** In-memory adapter: the book's fakes, used by the unit tests and runnable with STORE=memory. */
public final class InMemoryStore implements UnitOfWorkFactory {
    private final Map<String, Product> products = new HashMap<>();

    @Override
    public UnitOfWork begin() {
        return new InMemoryUnitOfWork();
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
