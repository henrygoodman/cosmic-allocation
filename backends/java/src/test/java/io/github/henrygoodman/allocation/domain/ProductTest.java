package io.github.henrygoodman.allocation.domain;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

import java.time.LocalDate;
import java.util.List;
import org.junit.jupiter.api.Test;

class ProductTest {
    private static OrderLine line(String id, int qty) {
        return new OrderLine(id, "LAMP", qty);
    }

    @Test
    void allocatingReducesAvailableQuantity() {
        Batch batch = new Batch("b1", "LAMP", 20, null);
        batch.allocate(line("o1", 2));
        assertThat(batch.availableQuantity()).isEqualTo(18);
    }

    @Test
    void cannotAllocateMoreThanAvailableOrWrongSku() {
        Batch batch = new Batch("b1", "LAMP", 1, null);
        assertThat(batch.canAllocate(line("o1", 2))).isFalse();
        assertThat(batch.canAllocate(new OrderLine("o1", "CHAIR", 1))).isFalse();
    }

    @Test
    void allocationIsIdempotent() {
        Batch batch = new Batch("b1", "LAMP", 20, null);
        batch.allocate(line("o1", 2));
        batch.allocate(line("o1", 2));
        assertThat(batch.availableQuantity()).isEqualTo(18);
    }

    @Test
    void prefersInStockThenEarliestEta() {
        Product product = new Product("LAMP", List.of(
                new Batch("later", "LAMP", 10, LocalDate.of(2030, 1, 20)),
                new Batch("soon", "LAMP", 10, LocalDate.of(2030, 1, 2)),
                new Batch("in-stock", "LAMP", 10, null)), 0);
        assertThat(product.allocate(line("o1", 1))).isEqualTo("in-stock");
        assertThat(product.allocate(line("o2", 10))).isEqualTo("soon");
    }

    @Test
    void outOfStockAndVersionBump() {
        Product product = new Product("LAMP", List.of(new Batch("b1", "LAMP", 1, null)), 7);
        product.allocate(line("o1", 1));
        assertThat(product.versionNumber()).isEqualTo(8);
        assertThatThrownBy(() -> product.allocate(line("o2", 1)))
                .isInstanceOf(OutOfStock.class)
                .hasMessage("Out of stock for sku LAMP");
    }
}
