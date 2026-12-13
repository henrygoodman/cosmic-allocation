package io.github.henrygoodman.allocation.service;

/**
 * Port: one atomic operation. Use with try-with-resources; closing without {@link #commit()}
 * discards every change (rollback).
 */
public interface UnitOfWork extends AutoCloseable {
    ProductRepository products();

    /** @throws ConcurrencyConflict if another unit of work changed the same product first */
    void commit();

    @Override
    void close();
}
