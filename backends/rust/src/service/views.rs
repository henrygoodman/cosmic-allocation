//! Read side (CQRS, Cosmic Python chapter 12). Queries return flat rows shaped for the API and skip
//! the unit of work, the repositories and the domain model: the Postgres adapter is plain SQL.

use std::future::Future;

use chrono::NaiveDate;
use serde::Serialize;

use super::StoreError;

#[derive(Debug, PartialEq, Serialize)]
pub struct ProductView {
    pub sku: String,
    pub instock: i64,
    pub incoming: i64,
}

#[derive(Debug, PartialEq, Serialize)]
pub struct BatchView {
    #[serde(rename = "ref")]
    pub reference: String,
    pub sku: String,
    pub qty: i64,
    pub available: i64,
    pub eta: Option<NaiveDate>,
}

#[derive(Debug, PartialEq, Serialize)]
pub struct AllocationView {
    pub orderid: String,
    pub sku: String,
    pub qty: i64,
    pub batchref: String,
}

pub trait Views: Clone + Send + Sync + 'static {
    fn products(&self) -> impl Future<Output = Result<Vec<ProductView>, StoreError>> + Send;
    fn batches(&self) -> impl Future<Output = Result<Vec<BatchView>, StoreError>> + Send;
    fn allocations(&self) -> impl Future<Output = Result<Vec<AllocationView>, StoreError>> + Send;
}
