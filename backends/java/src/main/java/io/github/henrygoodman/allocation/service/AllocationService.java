package io.github.henrygoodman.allocation.service;

import io.github.henrygoodman.allocation.domain.Batch;
import io.github.henrygoodman.allocation.domain.OrderLine;
import io.github.henrygoodman.allocation.domain.Product;
import java.time.LocalDate;
import java.util.List;

/**
 * Service layer (use cases). Plain Java: no Spring, no SQL. Its only dependency, a
 * {@link UnitOfWorkFactory}, is passed in through the constructor.
 */
public final class AllocationService {
    private final UnitOfWorkFactory uows;

    public AllocationService(UnitOfWorkFactory uows) {
        this.uows = uows;
    }

    public void addBatch(String reference, String sku, int qty, LocalDate eta) {
        try (UnitOfWork uow = uows.begin()) {
            Batch batch = new Batch(reference, sku, qty, eta);
            uow.products().get(sku).ifPresentOrElse(
                    product -> product.addBatch(batch),
                    () -> uow.products().add(new Product(sku, List.of(batch), 0)));
            uow.commit();
        }
    }

    public String allocate(String orderid, String sku, int qty) {
        OrderLine line = new OrderLine(orderid, sku, qty);
        try (UnitOfWork uow = uows.begin()) {
            Product product = uow.products().get(sku).orElseThrow(() -> new InvalidSku(sku));
            String batchref = product.allocate(line);
            uow.commit();
            return batchref;
        }
    }
}
