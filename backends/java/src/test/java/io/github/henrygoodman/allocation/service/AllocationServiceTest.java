package io.github.henrygoodman.allocation.service;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

import io.github.henrygoodman.allocation.adapters.memory.InMemoryStore;
import io.github.henrygoodman.allocation.domain.DuplicateBatch;
import io.github.henrygoodman.allocation.domain.OrderLine;
import io.github.henrygoodman.allocation.domain.OutOfStock;
import org.junit.jupiter.api.Test;

/** Service tests against the in-memory adapter: the Java version of the book's FakeUnitOfWork. */
class AllocationServiceTest {
    private final InMemoryStore uows = new InMemoryStore();
    private final AllocationService service = new AllocationService(uows);

    @Test
    void allocateReturnsBatchRefAndPersists() {
        service.addBatch("b1", "LAMP", 100, null);
        assertThat(service.allocate("o1", "LAMP", 10)).isEqualTo("b1");
        service.addBatch("b2", "LAMP", 100, null);
        assertThat(service.allocate("o2", "LAMP", 95)).isEqualTo("b2"); // b1 only has 90 left
    }

    @Test
    void invalidSkuAndOutOfStock() {
        service.addBatch("b1", "LAMP", 1, null);
        assertThatThrownBy(() -> service.allocate("o1", "NOPE", 1)).isInstanceOf(InvalidSku.class);
        assertThatThrownBy(() -> service.allocate("o1", "LAMP", 2)).isInstanceOf(OutOfStock.class);
    }

    @Test
    void aBatchReferenceCannotBeReused() {
        service.addBatch("b1", "LAMP", 10, null);
        service.addBatch("b2", "CHAIR", 10, null);
        service.allocate("o1", "LAMP", 10);
        for (String sku : new String[] {"LAMP", "CHAIR", "NEW"}) {
            assertThatThrownBy(() -> service.addBatch("b1", sku, 5, null)).as(sku).isInstanceOf(DuplicateBatch.class);
        }
        // b1 is still full, so o1's allocation survived.
        assertThatThrownBy(() -> service.allocate("o2", "LAMP", 1)).isInstanceOf(OutOfStock.class);
    }

    @Test
    void closingWithoutCommitDoesNotPersist() {
        service.addBatch("b1", "LAMP", 10, null);
        try (UnitOfWork uow = uows.begin()) {
            uow.products().get("LAMP").orElseThrow().allocate(new OrderLine("o1", "LAMP", 10));
        }
        assertThat(service.allocate("o2", "LAMP", 10)).isEqualTo("b1");
    }

    @Test
    void concurrentUpdateIsAConflict() {
        service.addBatch("b1", "LAMP", 10, null);
        try (UnitOfWork a = uows.begin(); UnitOfWork b = uows.begin()) {
            a.products().get("LAMP").orElseThrow().allocate(new OrderLine("o1", "LAMP", 1));
            b.products().get("LAMP").orElseThrow().allocate(new OrderLine("o2", "LAMP", 1));
            a.commit();
            assertThatThrownBy(b::commit).isInstanceOf(ConcurrencyConflict.class);
        }
    }
}
