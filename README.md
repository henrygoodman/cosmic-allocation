# cosmic-allocation

The allocation service from [*Architecture Patterns with Python*](https://www.cosmicpython.com/)
("Cosmic Python", Percival & Gregory), ported to **Rust**, **Java** and **Go**, behind one shared
HTTP contract and one Postgres schema.

The point is to learn how each ecosystem expresses the same design (domain model, repository,
unit of work, service layer, dependency injection, ports and adapters) without leaning on an ORM,
and to compare them side by side.

![The frontend: pick a backend and a product, place an order, and watch the API calls](docs/frontend.png)

## The domain

A shop sells products (SKUs). Stock arrives in **batches**, some already in the warehouse and some
still shipping with an ETA. When a customer orders, each **order line** is **allocated** to a batch:
in-stock batches first, then the earliest ETA. A **product** is the aggregate: all batches of one SKU
change together, guarded by a version number for optimistic concurrency.

## Layout

```
api/openapi.yaml        HTTP contract every backend implements (and serves, with Swagger UI)
db/migrations/          plain-SQL schema, shared by every backend
backends/rust/          axum + sqlx (driver only, hand-written SQL)
backends/java/          Spring Boot 4 (web only) + plain JDBC, Java 21
backends/go/            net/http + pgx (driver only, hand-written SQL)
frontend/               one static HTML page behind nginx; switches between the backends
docker-compose.yml      Postgres + all three backends + frontend, plus Redis and Mailpit for the Go backend
```

Each backend has the same four layers, and dependencies only point inwards:

```
entrypoints (HTTP)  ──▶  service layer (use cases + ports)  ──▶  domain model
                               ▲
adapters (Postgres, in-memory) ┘  implement the ports
composition root (main.rs / AppConfig.java / main.go) picks the adapters
```

| Concept | Rust | Java | Go |
|---|---|---|---|
| Domain model | plain structs, `Result` errors | plain classes, records, unchecked exceptions | plain structs, typed `error` values |
| Repository / UoW ports | traits with associated types | interfaces | small interfaces, satisfied implicitly |
| Dependency injection | generics, wired by hand in `main.rs` | constructor injection, wired in a Spring `@Configuration` | constructor functions, wired by hand in `main.go` |
| Read side (CQRS) | `Views` trait, plain SQL on the pool | `Views` interface, plain SQL over JDBC | `Views` interface, plain SQL on the pool |
| Transaction boundary | `UnitOfWork` owns an `sqlx::Transaction`; drop = rollback | `UnitOfWork` owns a JDBC `Connection`; try-with-resources = rollback | `UnitOfWork` owns a `pgx.Tx`; `defer Rollback` |
| Fakes for tests | `InMemoryStore` adapter | `InMemoryStore` adapter | `memory.Store` adapter |

## Run it

```bash
docker compose up --build              # UI :8080, Postgres :5432, Rust :8081, Java :8082, Go :8083, mail :8025

curl -X POST localhost:8081/batches  -H 'content-type: application/json' \
     -d '{"ref":"b1","sku":"SMALL-TABLE","qty":20,"eta":null}'
curl -X POST localhost:8082/allocate -H 'content-type: application/json' \
     -d '{"orderid":"o1","sku":"SMALL-TABLE","qty":2}'      # served by Java, from the batch Rust added
```

Without Docker, each backend runs on its own with an in-memory store (`STORE=memory`, the default):

```bash
cd backends/rust && cargo run          # Rust toolchain is pinned in rust-toolchain.toml
cd backends/java && ./mvnw spring-boot:run
cd backends/go   && go run ./cmd/allocation
```

Each backend serves the shared contract at `/openapi.yaml` and interactive Swagger UI docs at
`/docs` (e.g. <http://localhost:8081/docs>), so "Try it out" calls that backend. The spec is built
into each binary: Rust via `include_str!`, Java by copying it onto the classpath in `pom.xml`, Go
through `api/` being a tiny Go module (`go:embed` cannot reach outside a module).

Writes (`POST /batches`, `POST /allocate`) go through the unit of work and the domain model. Reads
(`GET /products`, `GET /batches`, `GET /allocations`) skip both: each is one SQL query returning rows
shaped for the API.

All three read the same variables: `STORE` (`memory` or `postgres`), the libpq `PG*` variables
(`PGHOST`, `PGPORT`, `PGUSER`, `PGPASSWORD`, `PGDATABASE`) and `PORT`.

Tests: `cargo test`, `./mvnw test` and `go test ./...`. Each tests the domain directly, the service layer against
the in-memory adapter, and the HTTP layer end to end.

## Roadmap (following the book)

The Go backend is finished and is the reference for the others; [its README](backends/go/README.md)
maps each chapter to the code. All three still share one HTTP contract and one schema.

- [x] Ch. 1–2: domain model, repository
- [x] Ch. 4–6: service layer, unit of work
- [x] Ch. 7: aggregates and optimistic concurrency (version number)
- [x] Ch. 12: CQRS views (plain SQL reads: `GET /products`, `/batches`, `/allocations`)
- [x] Frontend that can switch between the backends
- [ ] Maybe: a Kotlin backend for comparison with Java

| Still to port | Go | Rust | Java |
|---|---|---|---|
| Ch. 8–9: domain events, message bus, changing a batch's quantity | ✅ | | |
| Ch. 10: commands; failed event handlers are retried | ✅ | | |
| Ch. 11: events in and out over Redis | ✅ | | |
| Ch. 13: dependency injection and bootstrap, email notifications | ✅ | | |
| Integration tests against real Postgres | ✅ | | |
