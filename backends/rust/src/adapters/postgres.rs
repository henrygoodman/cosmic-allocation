//! Postgres adapter: hand-written SQL through sqlx (a driver, not an ORM). One transaction per
//! unit of work; dropping the transaction without committing rolls it back.

use std::collections::HashMap;

use chrono::NaiveDate;
use sqlx::postgres::{PgConnectOptions, PgPool, PgPoolOptions};
use sqlx::{Postgres, Transaction};

use super::Tracked;
use crate::domain::{Batch, OrderLine, Product};
use crate::service::views::{AllocationView, BatchView, ProductView, Views};
use crate::service::{ProductRepository, StoreError, UnitOfWork, UnitOfWorkFactory};

impl From<sqlx::Error> for StoreError {
    fn from(e: sqlx::Error) -> Self {
        StoreError::Backend(e.to_string())
    }
}

#[derive(Clone)]
pub struct PgStore {
    pool: PgPool,
}

impl PgStore {
    /// Connects using the standard libpq variables (PGHOST, PGPORT, PGUSER, PGPASSWORD, PGDATABASE).
    pub async fn connect() -> Result<Self, sqlx::Error> {
        let pool = PgPoolOptions::new()
            .max_connections(10)
            .connect_with(PgConnectOptions::new())
            .await?;
        Ok(Self { pool })
    }
}

pub struct PgProductRepository {
    tx: Transaction<'static, Postgres>,
    seen: HashMap<String, Tracked>,
}

pub struct PgUnitOfWork {
    products: PgProductRepository,
}

impl UnitOfWorkFactory for PgStore {
    type Uow = PgUnitOfWork;

    async fn begin(&self) -> Result<PgUnitOfWork, StoreError> {
        let tx = self.pool.begin().await?;
        Ok(PgUnitOfWork {
            products: PgProductRepository {
                tx,
                seen: HashMap::new(),
            },
        })
    }
}

impl PgProductRepository {
    async fn load(&mut self, sku: &str) -> Result<Option<Product>, StoreError> {
        let version: Option<(i32,)> =
            sqlx::query_as("SELECT version_number FROM products WHERE sku = $1")
                .bind(sku)
                .fetch_optional(&mut *self.tx)
                .await?;
        let Some((version,)) = version else {
            return Ok(None);
        };

        let rows: Vec<(String, i32, Option<NaiveDate>)> = sqlx::query_as(
            "SELECT reference, purchased_quantity, eta FROM batches WHERE sku = $1 ORDER BY id",
        )
        .bind(sku)
        .fetch_all(&mut *self.tx)
        .await?;
        let allocations: Vec<(String, String, i32)> = sqlx::query_as(
            "SELECT b.reference, a.orderid, a.qty FROM allocations a \
             JOIN batches b ON b.id = a.batch_id WHERE b.sku = $1",
        )
        .bind(sku)
        .fetch_all(&mut *self.tx)
        .await?;

        let batches =
            rows.into_iter()
                .map(|(reference, qty, eta)| {
                    let lines = allocations.iter().filter(|(r, ..)| *r == reference).map(
                        |(_, orderid, q)| OrderLine {
                            orderid: orderid.clone(),
                            sku: sku.to_owned(),
                            qty: *q as u32,
                        },
                    );
                    Batch::restore(&reference, sku, qty as u32, eta, lines)
                })
                .collect();
        Ok(Some(Product::new(sku, batches, version)))
    }

    async fn save(tx: &mut Transaction<'static, Postgres>, t: &Tracked) -> Result<(), StoreError> {
        let p = &t.product;
        let saved = match t.loaded_version {
            None => sqlx::query(
                "INSERT INTO products (sku, version_number) VALUES ($1, $2) ON CONFLICT DO NOTHING",
            )
            .bind(&p.sku)
            .bind(p.version_number)
            .execute(&mut **tx)
            .await?,
            // Optimistic concurrency: only succeeds if nobody committed a change since we loaded it.
            Some(loaded) => sqlx::query(
                "UPDATE products SET version_number = $2 WHERE sku = $1 AND version_number = $3",
            )
            .bind(&p.sku)
            .bind(p.version_number)
            .bind(loaded)
            .execute(&mut **tx)
            .await?,
        };
        if saved.rows_affected() == 0 {
            return Err(StoreError::Conflict(p.sku.clone()));
        }

        for batch in &p.batches {
            let id: Option<(i32,)> = sqlx::query_as(
                "INSERT INTO batches (reference, sku, purchased_quantity, eta) VALUES ($1, $2, $3, $4) \
                 ON CONFLICT (reference) DO UPDATE SET purchased_quantity = EXCLUDED.purchased_quantity, \
                 eta = EXCLUDED.eta WHERE batches.sku = EXCLUDED.sku RETURNING id",
            )
            .bind(&batch.reference)
            .bind(&batch.sku)
            .bind(batch.purchased_quantity() as i32)
            .bind(batch.eta)
            .fetch_optional(&mut **tx)
            .await?;
            let Some((id,)) = id else {
                return Err(StoreError::Backend(format!(
                    "batch reference {} belongs to another sku",
                    batch.reference
                )));
            };
            sqlx::query("DELETE FROM allocations WHERE batch_id = $1")
                .bind(id)
                .execute(&mut **tx)
                .await?;
            for line in batch.allocations() {
                sqlx::query(
                    "INSERT INTO allocations (batch_id, orderid, sku, qty) VALUES ($1, $2, $3, $4)",
                )
                .bind(id)
                .bind(&line.orderid)
                .bind(&line.sku)
                .bind(line.qty as i32)
                .execute(&mut **tx)
                .await?;
            }
        }
        Ok(())
    }
}

impl ProductRepository for PgProductRepository {
    async fn get<'a>(&'a mut self, sku: &'a str) -> Result<Option<&'a mut Product>, StoreError> {
        if !self.seen.contains_key(sku) {
            if let Some(product) = self.load(sku).await? {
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

impl UnitOfWork for PgUnitOfWork {
    type Products = PgProductRepository;

    fn products(&mut self) -> &mut PgProductRepository {
        &mut self.products
    }

    async fn commit(self) -> Result<(), StoreError> {
        let PgProductRepository { mut tx, seen } = self.products;
        for tracked in seen.values() {
            PgProductRepository::save(&mut tx, tracked).await?;
        }
        tx.commit().await?;
        Ok(())
    }
}

/// Read side: one SELECT per view, straight from the pool. No transaction, no aggregates.
impl Views for PgStore {
    async fn products(&self) -> Result<Vec<ProductView>, StoreError> {
        let rows: Vec<(String, i64, i64)> = sqlx::query_as(
            "SELECT p.sku, \
                    COALESCE(SUM(b.available) FILTER (WHERE b.eta IS NULL), 0)::bigint, \
                    COALESCE(SUM(b.available) FILTER (WHERE b.eta IS NOT NULL), 0)::bigint \
             FROM products p \
             LEFT JOIN (SELECT b.sku, b.eta, b.purchased_quantity - COALESCE(SUM(a.qty), 0) AS available \
                        FROM batches b LEFT JOIN allocations a ON a.batch_id = b.id \
                        GROUP BY b.id) b ON b.sku = p.sku \
             GROUP BY p.sku ORDER BY p.sku",
        )
        .fetch_all(&self.pool)
        .await?;
        Ok(rows
            .into_iter()
            .map(|(sku, instock, incoming)| ProductView {
                sku,
                instock,
                incoming,
            })
            .collect())
    }

    async fn batches(&self) -> Result<Vec<BatchView>, StoreError> {
        let rows: Vec<(String, String, i64, i64, Option<NaiveDate>)> = sqlx::query_as(
            "SELECT b.reference, b.sku, b.purchased_quantity::bigint, \
                    (b.purchased_quantity - COALESCE(SUM(a.qty), 0))::bigint, b.eta \
             FROM batches b LEFT JOIN allocations a ON a.batch_id = b.id \
             GROUP BY b.id ORDER BY b.sku, b.eta NULLS FIRST, b.id",
        )
        .fetch_all(&self.pool)
        .await?;
        Ok(rows
            .into_iter()
            .map(|(reference, sku, qty, available, eta)| BatchView {
                reference,
                sku,
                qty,
                available,
                eta,
            })
            .collect())
    }

    async fn allocations(&self) -> Result<Vec<AllocationView>, StoreError> {
        let rows: Vec<(String, String, i64, String)> = sqlx::query_as(
            "SELECT a.orderid, a.sku, a.qty::bigint, b.reference \
             FROM allocations a JOIN batches b ON b.id = a.batch_id \
             ORDER BY a.orderid, a.sku, b.id",
        )
        .fetch_all(&self.pool)
        .await?;
        Ok(rows
            .into_iter()
            .map(|(orderid, sku, qty, batchref)| AllocationView {
                orderid,
                sku,
                qty,
                batchref,
            })
            .collect())
    }
}
