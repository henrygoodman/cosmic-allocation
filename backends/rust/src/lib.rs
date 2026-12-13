//! Allocation service, a Rust port of "Architecture Patterns with Python" (Cosmic Python).
//!
//! Dependencies point inwards: `entrypoints` → `service` → `domain`. `adapters` implement the
//! ports declared in `service::ports`, and `main.rs` (the composition root) wires them together.

pub mod adapters;
pub mod domain;
pub mod entrypoints;
pub mod service;
