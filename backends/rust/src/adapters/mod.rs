//! Adapters: concrete implementations of the service layer's ports.

pub mod memory;
pub mod postgres;

use crate::domain::Product;

/// A product loaded or added in this unit of work. `loaded_version` is `None` for new products and
/// is the optimistic-concurrency check on commit otherwise.
pub(crate) struct Tracked {
    pub loaded_version: Option<i32>,
    pub product: Product,
}
