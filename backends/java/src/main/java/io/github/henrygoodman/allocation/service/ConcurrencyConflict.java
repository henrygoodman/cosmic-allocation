package io.github.henrygoodman.allocation.service;

public class ConcurrencyConflict extends RuntimeException {
    public ConcurrencyConflict(String sku) {
        super("Concurrent update to sku " + sku + ", please retry");
    }
}
