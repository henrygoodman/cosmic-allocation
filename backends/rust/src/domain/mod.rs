//! Domain model: no I/O, no framework types. Mirrors Cosmic Python chapters 1 and 7.

use std::collections::BTreeSet;

use chrono::NaiveDate;

#[derive(Debug, Clone, PartialEq, Eq, PartialOrd, Ord, Hash)]
pub struct OrderLine {
    pub orderid: String,
    pub sku: String,
    pub qty: u32,
}

#[derive(Debug, thiserror::Error, PartialEq, Eq)]
#[error("Out of stock for sku {0}")]
pub struct OutOfStock(pub String);

/// The reference is taken, by a batch of this SKU or any other.
#[derive(Debug, thiserror::Error, PartialEq, Eq)]
#[error("Batch {0} already exists")]
pub struct DuplicateBatch(pub String);

#[derive(Debug, Clone)]
pub struct Batch {
    pub reference: String,
    pub sku: String,
    pub eta: Option<NaiveDate>,
    purchased_quantity: u32,
    allocations: BTreeSet<OrderLine>,
}

impl Batch {
    pub fn new(reference: &str, sku: &str, qty: u32, eta: Option<NaiveDate>) -> Self {
        Self {
            reference: reference.into(),
            sku: sku.into(),
            eta,
            purchased_quantity: qty,
            allocations: BTreeSet::new(),
        }
    }

    /// Rebuild a batch from storage with its existing allocations (no availability check).
    pub fn restore(
        reference: &str,
        sku: &str,
        qty: u32,
        eta: Option<NaiveDate>,
        allocations: impl IntoIterator<Item = OrderLine>,
    ) -> Self {
        Self {
            allocations: allocations.into_iter().collect(),
            ..Self::new(reference, sku, qty, eta)
        }
    }

    pub fn purchased_quantity(&self) -> u32 {
        self.purchased_quantity
    }

    pub fn allocations(&self) -> impl Iterator<Item = &OrderLine> {
        self.allocations.iter()
    }

    pub fn allocated_quantity(&self) -> u32 {
        self.allocations.iter().map(|l| l.qty).sum()
    }

    pub fn available_quantity(&self) -> i64 {
        i64::from(self.purchased_quantity) - i64::from(self.allocated_quantity())
    }

    pub fn can_allocate(&self, line: &OrderLine) -> bool {
        self.sku == line.sku && self.available_quantity() >= i64::from(line.qty)
    }

    pub fn allocate(&mut self, line: OrderLine) {
        if self.can_allocate(&line) {
            self.allocations.insert(line);
        }
    }

    pub fn deallocate(&mut self, line: &OrderLine) {
        self.allocations.remove(line);
    }

    /// In-stock batches (no ETA) come first, then earliest ETA.
    fn sort_key(&self) -> (bool, Option<NaiveDate>) {
        (self.eta.is_some(), self.eta)
    }
}

/// Aggregate root: all batches of one SKU change together, guarded by `version_number`.
#[derive(Debug, Clone)]
pub struct Product {
    pub sku: String,
    pub batches: Vec<Batch>,
    pub version_number: i32,
}

impl Product {
    pub fn new(sku: &str, batches: Vec<Batch>, version_number: i32) -> Self {
        Self {
            sku: sku.into(),
            batches,
            version_number,
        }
    }

    /// Can only see this product's batches. The store rejects references used by another SKU.
    pub fn add_batch(&mut self, batch: Batch) -> Result<(), DuplicateBatch> {
        if self.batches.iter().any(|b| b.reference == batch.reference) {
            return Err(DuplicateBatch(batch.reference));
        }
        self.batches.push(batch);
        self.version_number += 1;
        Ok(())
    }

    pub fn allocate(&mut self, line: OrderLine) -> Result<String, OutOfStock> {
        let batch = self
            .batches
            .iter_mut()
            .filter(|b| b.can_allocate(&line))
            .min_by_key(|b| b.sort_key())
            .ok_or_else(|| OutOfStock(line.sku.clone()))?;
        batch.allocate(line);
        self.version_number += 1;
        Ok(batch.reference.clone())
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn line(qty: u32) -> OrderLine {
        OrderLine {
            orderid: "o1".into(),
            sku: "LAMP".into(),
            qty,
        }
    }

    fn date(d: u32) -> Option<NaiveDate> {
        NaiveDate::from_ymd_opt(2030, 1, d)
    }

    #[test]
    fn allocating_reduces_available_quantity() {
        let mut b = Batch::new("b1", "LAMP", 20, None);
        b.allocate(line(2));
        assert_eq!(b.available_quantity(), 18);
    }

    #[test]
    fn cannot_allocate_more_than_available_or_wrong_sku() {
        let b = Batch::new("b1", "LAMP", 1, None);
        assert!(!b.can_allocate(&line(2)));
        let other = OrderLine {
            sku: "CHAIR".into(),
            ..line(1)
        };
        assert!(!b.can_allocate(&other));
    }

    #[test]
    fn allocation_is_idempotent() {
        let mut b = Batch::new("b1", "LAMP", 20, None);
        b.allocate(line(2));
        b.allocate(line(2));
        assert_eq!(b.available_quantity(), 18);
    }

    #[test]
    fn prefers_in_stock_then_earliest_eta() {
        let mut p = Product::new(
            "LAMP",
            vec![
                Batch::new("later", "LAMP", 10, date(20)),
                Batch::new("soon", "LAMP", 10, date(2)),
                Batch::new("in-stock", "LAMP", 10, None),
            ],
            0,
        );
        assert_eq!(p.allocate(line(1)).unwrap(), "in-stock");
        p.batches.retain(|b| b.reference != "in-stock");
        assert_eq!(p.allocate(line(1)).unwrap(), "soon");
    }

    #[test]
    fn out_of_stock_and_version_bump() {
        let mut p = Product::new("LAMP", vec![Batch::new("b1", "LAMP", 1, None)], 7);
        p.allocate(line(1)).unwrap();
        assert_eq!(p.version_number, 8);
        assert_eq!(
            p.allocate(OrderLine {
                orderid: "o2".into(),
                ..line(1)
            }),
            Err(OutOfStock("LAMP".into()))
        );
    }
}
