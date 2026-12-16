# Rust backend

axum for HTTP, sqlx as a plain Postgres driver (runtime queries, no macros, no ORM), tokio.

```
src/domain/          Product (aggregate), Batch, OrderLine, OutOfStock
src/service/         use cases (add_batch, allocate) and ports.rs (ProductRepository, UnitOfWork, UnitOfWorkFactory);
                     views.rs is the read side (plain SQL, no unit of work)
src/adapters/        memory.rs (fake/in-process) and postgres.rs (hand-written SQL)
src/entrypoints/     http.rs (axum router, JSON <-> service, errors -> status codes)
src/main.rs          composition root: STORE=memory|postgres picks the adapter
```

The ports are traits with associated types and `impl Future + Send` methods, so the service layer
and handlers are generic over the store with no boxing and no `async-trait`.

```bash
cargo test
cargo run                                            # in-memory store on :8080
STORE=postgres PGHOST=localhost PGUSER=allocation PGPASSWORD=allocation PGDATABASE=allocation cargo run
```
