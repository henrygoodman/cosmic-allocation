package io.github.henrygoodman.allocation.domain;

/** Value object: equal by value, immutable. */
public record OrderLine(String orderid, String sku, int qty) {}
