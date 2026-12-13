package io.github.henrygoodman.allocation.service;

import io.github.henrygoodman.allocation.domain.Product;
import java.util.Optional;

/**
 * Port: collection-like access to Product aggregates. Products returned by {@link #get} are tracked,
 * and changes to them are saved when the owning unit of work commits.
 */
public interface ProductRepository {
    Optional<Product> get(String sku);

    void add(Product product);
}
