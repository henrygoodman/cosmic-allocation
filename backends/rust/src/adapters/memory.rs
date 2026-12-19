//! In-memory store: used by the unit tests (the book's fakes) and runnable with `STORE=memory`.

use std::collections::HashMap;
use std::sync::{Arc, Mutex};

use super::Tracked;
use crate::domain::{DuplicateBatch, Product};
use crate::service::views::{AllocationView, BatchView, ProductView, Views};
use crate::service::{ProductRepository, StoreError, UnitOfWork, UnitOfWorkFactory};

#[derive(Clone, Default)]
pub struct InMemoryStore {
    products: Arc<Mutex<HashMap<String, Product>>>,
}

pub struct InMemoryRepository {
    store: Arc<Mutex<HashMap<String, Product>>>,
    seen: HashMap<String, Tracked>,
}

pub struct InMemoryUnitOfWork {
    products: InMemoryRepository,
}

impl UnitOfWorkFactory for InMemoryStore {
    type Uow = InMemoryUnitOfWork;

    async fn begin(&self) -> Result<InMemoryUnitOfWork, StoreError> {
        let products = InMemoryRepository {
            store: Arc::clone(&self.products),
            seen: HashMap::new(),
        };
        Ok(InMemoryUnitOfWork { products })
    }
}

impl ProductRepository for InMemoryRepository {
    async fn get<'a>(&'a mut self, sku: &'a str) -> Result<Option<&'a mut Product>, StoreError> {
        if !self.seen.contains_key(sku) {
            let stored = self.store.lock().expect("store lock").get(sku).cloned();
            if let Some(product) = stored {
                let tracked = Tracked {
                    loaded_version: Some(product.version_number),
                    product,
                };
                self.seen.insert(sku.to_owned(), tracked);
            }
        }
        Ok(self.seen.get_mut(sku).map(|t| &mut t.product))
    }

    fn add(&mut self, product: Product) {
        self.seen.insert(
            product.sku.clone(),
            Tracked {
                loaded_version: None,
                product,
            },
        );
    }
}

impl UnitOfWork for InMemoryUnitOfWork {
    type Products = InMemoryRepository;

    fn products(&mut self) -> &mut InMemoryRepository {
        &mut self.products
    }

    async fn commit(self) -> Result<(), StoreError> {
        let mut store = self.products.store.lock().expect("store lock");
        // Check every product first so a conflict leaves the store untouched (all or nothing).
        for (sku, tracked) in &self.products.seen {
            let current = store.get(sku).map(|p| p.version_number);
            if current != tracked.loaded_version {
                return Err(StoreError::Conflict(sku.clone()));
            }
            // Like the UNIQUE constraint in Postgres: no other SKU may have the same reference.
            let mut others = store
                .values()
                .filter(|p| p.sku != *sku)
                .flat_map(|p| &p.batches);
            let ours = &tracked.product.batches;
            if let Some(b) = others.find(|o| ours.iter().any(|b| b.reference == o.reference)) {
                return Err(DuplicateBatch(b.reference.clone()).into());
            }
        }
        for (sku, tracked) in self.products.seen {
            store.insert(sku, tracked.product);
        }
        Ok(())
    }
}

/// Same results as the SQL in `postgres.rs`, computed from the stored aggregates.
impl Views for InMemoryStore {
    async fn products(&self) -> Result<Vec<ProductView>, StoreError> {
        let store = self.products.lock().expect("store lock");
        let available = |p: &Product, incoming: bool| {
            p.batches
                .iter()
                .filter(|b| b.eta.is_some() == incoming)
                .map(|b| b.available_quantity())
                .sum()
        };
        let mut rows: Vec<_> = store
            .values()
            .map(|p| ProductView {
                sku: p.sku.clone(),
                instock: available(p, false),
                incoming: available(p, true),
            })
            .collect();
        rows.sort_by(|a, b| a.sku.cmp(&b.sku));
        Ok(rows)
    }

    async fn batches(&self) -> Result<Vec<BatchView>, StoreError> {
        let store = self.products.lock().expect("store lock");
        let mut rows: Vec<_> = store
            .values()
            .flat_map(|p| &p.batches)
            .map(|b| BatchView {
                reference: b.reference.clone(),
                sku: b.sku.clone(),
                qty: b.purchased_quantity().into(),
                available: b.available_quantity(),
                eta: b.eta,
            })
            .collect();
        // `None` sorts before `Some`, so in-stock batches come first.
        rows.sort_by(|a, b| (&a.sku, a.eta).cmp(&(&b.sku, b.eta)));
        Ok(rows)
    }

    async fn allocations(&self) -> Result<Vec<AllocationView>, StoreError> {
        let store = self.products.lock().expect("store lock");
        let mut rows = Vec::new();
        for batch in store.values().flat_map(|p| &p.batches) {
            rows.extend(batch.allocations().map(|line| AllocationView {
                orderid: line.orderid.clone(),
                sku: line.sku.clone(),
                qty: line.qty.into(),
                batchref: batch.reference.clone(),
            }));
        }
        rows.sort_by(|a, b| (&a.orderid, &a.sku).cmp(&(&b.orderid, &b.sku)));
        Ok(rows)
    }
}
