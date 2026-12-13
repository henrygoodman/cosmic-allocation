//! Composition root: the only place that chooses concrete adapters ("dependency injection" by hand).
//!
//!   STORE=memory   (default) in-process store, nothing to set up
//!   STORE=postgres uses PGHOST, PGPORT, PGUSER, PGPASSWORD, PGDATABASE
//!   PORT           HTTP port, default 8080

use allocation::adapters::{memory::InMemoryStore, postgres::PgStore};
use allocation::entrypoints::http::router;

#[tokio::main]
async fn main() {
    let store = std::env::var("STORE").unwrap_or_else(|_| "memory".into());
    let app = match store.as_str() {
        "postgres" => router(
            PgStore::connect()
                .await
                .expect("could not connect to Postgres"),
        ),
        "memory" => router(InMemoryStore::default()),
        other => panic!("unknown STORE {other:?}; use memory or postgres"),
    };
    let port: u16 = std::env::var("PORT")
        .ok()
        .and_then(|p| p.parse().ok())
        .unwrap_or(8080);
    let listener = tokio::net::TcpListener::bind(("0.0.0.0", port))
        .await
        .expect("bind");
    println!("allocation (rust, {store} store) listening on :{port}");
    axum::serve(listener, app).await.expect("server");
}
