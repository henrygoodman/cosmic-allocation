package io.github.henrygoodman.allocation.service;

public class InvalidSku extends RuntimeException {
    public InvalidSku(String sku) {
        super("Invalid sku " + sku);
    }
}
