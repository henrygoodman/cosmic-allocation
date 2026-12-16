# Go backend

Standard library `net/http` (method-aware routing from Go 1.22), pgx as a plain Postgres driver
(hand-written SQL, no ORM). Dependency injection by hand in `cmd/allocation/main.go`.

```
internal/domain/                Product (aggregate), Batch, OrderLine, OutOfStockError
internal/service/               use cases (Service.AddBatch, Service.Allocate) and ports.go
                                (ProductRepository, UnitOfWork, UnitOfWorkFactory, ConflictError);
                                views.go is the read side (plain SQL, no unit of work)
internal/adapters/memory/       in-process store (the book's fakes)
internal/adapters/postgres/     pgx transaction per unit of work, hand-written SQL
internal/entrypoints/httpapi/   net/http handlers, JSON <-> service, errors -> status codes
cmd/allocation/                 composition root: STORE=memory|postgres picks the adapter
```

Ports are small interfaces defined where they are used (the service package); the adapters satisfy
them implicitly. A unit of work is used with `defer uow.Rollback(ctx)`, and Rollback after a
successful Commit is a no-op, which is Go's version of drop / try-with-resources.

```bash
go test ./...
go run ./cmd/allocation                              # in-memory store on :8080
STORE=postgres PGHOST=localhost PGUSER=allocation PGPASSWORD=allocation PGDATABASE=allocation go run ./cmd/allocation
```
