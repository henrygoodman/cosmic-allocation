package io.github.henrygoodman.allocation.domain;

import java.util.ArrayList;
import java.util.Collections;
import java.util.List;

/** Aggregate root: all batches of one SKU change together, guarded by {@code versionNumber}. */
public class Product {
    private final String sku;
    private final List<Batch> batches;
    private int versionNumber;

    public Product(String sku, List<Batch> batches, int versionNumber) {
        this.sku = sku;
        this.batches = new ArrayList<>(batches);
        this.versionNumber = versionNumber;
    }

    public String sku() { return sku; }
    public List<Batch> batches() { return Collections.unmodifiableList(batches); }
    public int versionNumber() { return versionNumber; }

    public void addBatch(Batch batch) {
        batches.add(batch);
    }

    public String allocate(OrderLine line) {
        Batch batch = batches.stream()
                .filter(b -> b.canAllocate(line))
                .min(Batch.PREFERENCE)
                .orElseThrow(() -> new OutOfStock(line.sku()));
        batch.allocate(line);
        versionNumber++;
        return batch.reference();
    }

    /** Deep copy, so an in-memory store behaves like a database (changes are invisible until commit). */
    public Product copy() {
        return new Product(sku, batches.stream().map(Batch::copy).toList(), versionNumber);
    }
}
