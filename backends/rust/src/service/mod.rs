//! Service layer (use cases). Depends only on the domain and on the ports in `ports`.

pub mod ports;
pub mod views;

use chrono::NaiveDate;

use crate::domain::{Batch, DuplicateBatch, OrderLine, OutOfStock, Product};
pub use ports::{ProductRepository, StoreError, UnitOfWork, UnitOfWorkFactory};

#[derive(Debug, thiserror::Error)]
pub enum ServiceError {
    #[error("Invalid sku {0}")]
    InvalidSku(String),
    #[error(transparent)]
    OutOfStock(#[from] OutOfStock),
    #[error(transparent)]
    DuplicateBatch(#[from] DuplicateBatch),
    #[error(transparent)]
    Store(#[from] StoreError),
}

pub async fn add_batch<F: UnitOfWorkFactory>(
    uows: &F,
    reference: &str,
    sku: &str,
    qty: u32,
    eta: Option<NaiveDate>,
) -> Result<(), ServiceError> {
    let mut uow = uows.begin().await?;
    let products = uow.products();
    let batch = Batch::new(reference, sku, qty, eta);
    match products.get(sku).await? {
        Some(product) => product.add_batch(batch)?,
        None => products.add(Product::new(sku, vec![batch], 0)),
    }
    uow.commit().await?;
    Ok(())
}

pub async fn allocate<F: UnitOfWorkFactory>(
    uows: &F,
    orderid: &str,
    sku: &str,
    qty: u32,
) -> Result<String, ServiceError> {
    let line = OrderLine {
        orderid: orderid.into(),
        sku: sku.into(),
        qty,
    };
    let mut uow = uows.begin().await?;
    let product = uow
        .products()
        .get(sku)
        .await?
        .ok_or_else(|| ServiceError::InvalidSku(sku.into()))?;
    let batchref = product.allocate(line)?;
    uow.commit().await?;
    Ok(batchref)
}

#[cfg(test)]
mod tests {
    //! Service tests run against the in-memory adapter, the Rust version of the book's FakeUnitOfWork.
    use super::*;
    use crate::adapters::memory::InMemoryStore;

    #[tokio::test]
    async fn allocate_returns_batch_ref_and_persists() {
        let uows = InMemoryStore::default();
        add_batch(&uows, "b1", "LAMP", 100, None).await.unwrap();
        assert_eq!(allocate(&uows, "o1", "LAMP", 10).await.unwrap(), "b1");
        // A second allocation sees the first one, so the commit really persisted it.
        add_batch(&uows, "b2", "LAMP", 100, None).await.unwrap();
        assert_eq!(allocate(&uows, "o2", "LAMP", 95).await.unwrap(), "b2");
    }

    #[tokio::test]
    async fn invalid_sku_and_out_of_stock() {
        let uows = InMemoryStore::default();
        add_batch(&uows, "b1", "LAMP", 1, None).await.unwrap();
        assert!(matches!(
            allocate(&uows, "o1", "NOPE", 1).await,
            Err(ServiceError::InvalidSku(_))
        ));
        assert!(matches!(
            allocate(&uows, "o1", "LAMP", 2).await,
            Err(ServiceError::OutOfStock(_))
        ));
    }

    #[tokio::test]
    async fn a_batch_reference_cannot_be_reused() {
        let uows = InMemoryStore::default();
        add_batch(&uows, "b1", "LAMP", 10, None).await.unwrap();
        add_batch(&uows, "b2", "CHAIR", 10, None).await.unwrap();
        allocate(&uows, "o1", "LAMP", 10).await.unwrap();
        for sku in ["LAMP", "CHAIR", "NEW"] {
            let err = add_batch(&uows, "b1", sku, 5, None).await.unwrap_err();
            assert_eq!(err.to_string(), "Batch b1 already exists", "{sku}");
        }
        // b1 is still full, so o1's allocation survived.
        assert!(matches!(
            allocate(&uows, "o2", "LAMP", 1).await,
            Err(ServiceError::OutOfStock(_))
        ));
    }

    #[tokio::test]
    async fn dropped_unit_of_work_does_not_persist() {
        let uows = InMemoryStore::default();
        add_batch(&uows, "b1", "LAMP", 10, None).await.unwrap();
        {
            let mut uow = uows.begin().await.unwrap();
            uow.products()
                .get("LAMP")
                .await
                .unwrap()
                .unwrap()
                .batches
                .clear();
            // no commit: dropped here
        }
        assert_eq!(allocate(&uows, "o1", "LAMP", 1).await.unwrap(), "b1");
    }

    #[tokio::test]
    async fn concurrent_update_is_a_conflict() {
        let uows = InMemoryStore::default();
        add_batch(&uows, "b1", "LAMP", 10, None).await.unwrap();
        let line = |id: &str| OrderLine {
            orderid: id.into(),
            sku: "LAMP".into(),
            qty: 1,
        };
        let (mut a, mut b) = (uows.begin().await.unwrap(), uows.begin().await.unwrap());
        a.products()
            .get("LAMP")
            .await
            .unwrap()
            .unwrap()
            .allocate(line("o1"))
            .unwrap();
        b.products()
            .get("LAMP")
            .await
            .unwrap()
            .unwrap()
            .allocate(line("o2"))
            .unwrap();
        a.commit().await.unwrap();
        assert!(matches!(b.commit().await, Err(StoreError::Conflict(_))));
    }
}
