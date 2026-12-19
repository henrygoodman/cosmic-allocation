//! Ports: what the service layer needs from the outside world. Adapters implement these.
//!
//! Methods return `impl Future + Send` (rather than `async fn`) so that generic callers, such as
//! axum handlers, are still `Send` without boxing or the `async-trait` crate.

use std::future::Future;

use crate::domain::{DuplicateBatch, Product};

#[derive(Debug, thiserror::Error)]
pub enum StoreError {
    #[error("Concurrent update to sku {0}, please retry")]
    Conflict(String),
    #[error(transparent)]
    DuplicateBatch(#[from] DuplicateBatch),
    #[error("storage error: {0}")]
    Backend(String),
}

/// Collection-like access to `Product` aggregates. Products returned by `get` are tracked, and
/// changes to them are saved when the owning unit of work commits.
pub trait ProductRepository: Send {
    fn get<'a>(
        &'a mut self,
        sku: &'a str,
    ) -> impl Future<Output = Result<Option<&'a mut Product>, StoreError>> + Send + 'a;

    fn add(&mut self, product: Product);
}

/// One atomic operation. Dropping it without `commit` discards every change (rollback).
pub trait UnitOfWork: Send {
    type Products: ProductRepository;

    fn products(&mut self) -> &mut Self::Products;

    fn commit(self) -> impl Future<Output = Result<(), StoreError>> + Send;
}

/// Starts units of work. This is the one dependency the service layer and the HTTP layer receive.
pub trait UnitOfWorkFactory: Clone + Send + Sync + 'static {
    type Uow: UnitOfWork;

    fn begin(&self) -> impl Future<Output = Result<Self::Uow, StoreError>> + Send;
}
