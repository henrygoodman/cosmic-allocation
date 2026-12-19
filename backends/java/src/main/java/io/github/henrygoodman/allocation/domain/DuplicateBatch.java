package io.github.henrygoodman.allocation.domain;

/** The reference is taken, by a batch of this SKU or any other. */
public class DuplicateBatch extends RuntimeException {
    public DuplicateBatch(String reference) {
        super("Batch " + reference + " already exists");
    }
}
