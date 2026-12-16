package io.github.henrygoodman.allocation.service;

import java.time.LocalDate;
import java.util.List;

/**
 * Read side (CQRS, Cosmic Python chapter 12). Queries return flat rows shaped for the API and skip
 * the unit of work, the repositories and the domain model: the JDBC adapter is plain SQL.
 */
public interface Views {
    List<ProductView> products();

    List<BatchView> batches();

    List<AllocationView> allocations();

    record ProductView(String sku, long instock, long incoming) {}

    record BatchView(String ref, String sku, long qty, long available, LocalDate eta) {}

    record AllocationView(String orderid, String sku, long qty, String batchref) {}
}
