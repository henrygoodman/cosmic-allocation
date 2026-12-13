package io.github.henrygoodman.allocation.domain;

public class OutOfStock extends RuntimeException {
    public OutOfStock(String sku) {
        super("Out of stock for sku " + sku);
    }
}
