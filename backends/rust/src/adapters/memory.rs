//! In-memory store: used by the unit tests (the book's fakes) and runnable with `STORE=memory`.

use std::collections::HashMap;
use std::sync::{Arc, Mutex};

use super::Tracked;
use crate::domain::Product;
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
        }
        for (sku, tracked) in self.products.seen {
            store.insert(sku, tracked.product);
        }
        Ok(())
    }
}
