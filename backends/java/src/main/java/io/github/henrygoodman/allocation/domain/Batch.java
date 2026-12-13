package io.github.henrygoodman.allocation.domain;

import java.time.LocalDate;
import java.util.Collection;
import java.util.Collections;
import java.util.Comparator;
import java.util.LinkedHashSet;
import java.util.Set;

/** Entity: identified by its reference. A batch of stock, in the warehouse (no ETA) or on its way. */
public class Batch {
    /** In-stock batches first, then earliest ETA. */
    static final Comparator<Batch> PREFERENCE =
            Comparator.comparing(Batch::eta, Comparator.nullsFirst(Comparator.naturalOrder()));

    private final String reference;
    private final String sku;
    private final LocalDate eta;
    private final int purchasedQuantity;
    private final Set<OrderLine> allocations = new LinkedHashSet<>();

    public Batch(String reference, String sku, int purchasedQuantity, LocalDate eta) {
        this.reference = reference;
        this.sku = sku;
        this.purchasedQuantity = purchasedQuantity;
        this.eta = eta;
    }

    /** Rebuild a batch from storage with its existing allocations (no availability check). */
    public static Batch restore(String reference, String sku, int qty, LocalDate eta, Collection<OrderLine> lines) {
        Batch batch = new Batch(reference, sku, qty, eta);
        batch.allocations.addAll(lines);
        return batch;
    }

    Batch copy() {
        return restore(reference, sku, purchasedQuantity, eta, allocations);
    }

    public String reference() { return reference; }
    public String sku() { return sku; }
    public LocalDate eta() { return eta; }
    public int purchasedQuantity() { return purchasedQuantity; }
    public Set<OrderLine> allocations() { return Collections.unmodifiableSet(allocations); }

    public int allocatedQuantity() {
        return allocations.stream().mapToInt(OrderLine::qty).sum();
    }

    public int availableQuantity() {
        return purchasedQuantity - allocatedQuantity();
    }

    public boolean canAllocate(OrderLine line) {
        return sku.equals(line.sku()) && availableQuantity() >= line.qty();
    }

    public void allocate(OrderLine line) {
        if (canAllocate(line)) {
            allocations.add(line);
        }
    }

    public void deallocate(OrderLine line) {
        allocations.remove(line);
    }
}
