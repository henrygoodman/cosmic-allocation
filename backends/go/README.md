# Go backend

Standard library `net/http` (method-aware routing from Go 1.22), pgx as a plain Postgres driver
(hand-written SQL, no ORM) and go-redis. Dependency injection by hand in `internal/bootstrap`.

This is the reference port: it covers the whole book, so use it as a guide for the others.

```
internal/domain/                    Product (aggregate), Batch, OrderLine, commands and events
internal/service/                   handlers.go (one per message), messagebus.go, ports.go,
                                    views.go (read side: plain SQL, no unit of work)
internal/adapters/memory/           in-process store (the book's fakes)
internal/adapters/postgres/         pgx transaction per unit of work, hand-written SQL
internal/adapters/redis/            publishes events to other systems
internal/adapters/email/            sends notifications over SMTP
internal/adapters/logging/          stands in for Redis and email when they are not configured
internal/entrypoints/httpapi/       net/http: JSON <-> commands and views, errors -> status codes
internal/entrypoints/redisconsumer/ Redis messages -> commands
internal/bootstrap/                 composition root: handlers to messages, adapters to handlers
cmd/allocation/, cmd/eventconsumer/ the two programs, one per entrypoint
```

## How a message flows

Shrinking a batch so that an order no longer fits:

```
Redis change_batch_quantity
  └▶ ChangeBatchQuantity (command)      transaction 1: shrink the batch, drop the line
       └▶ Deallocated (event)           transaction 2: allocate the line again
            ├▶ Allocated (event)        published to Redis as line_allocated
            └▶ or OutOfStock (event)    emailed
```

## Chapter by chapter

A good order to port in. Each step works, and can be tested, before the next.

| Chapter | What to port | Where |
|---|---|---|
| 8 | Products record events. Committing hands them over, and the bus runs their handlers | `domain/events.go`, `domain/model.go`, `service/messagebus.go` |
| 9 | Handlers replace service functions. `ChangeBatchQuantity`, `GetByBatchRef`, reallocation | `service/handlers.go`, both stores |
| 10 | Commands have one handler and report errors. Events have many, retried and then logged | `domain/commands.go`, `service/messagebus.go` |
| 12 | Commands return no data, so `POST /allocate` reads the batch back from a view | `httpapi/handler.go`, `service/views.go` |
| 13 | One place wires handlers and adapters. Email behind a port | `bootstrap/`, `adapters/email/` |
| 11 | Redis: a second entrypoint, and a publisher | `redisconsumer/`, `adapters/redis/`, `cmd/eventconsumer/` |

Where this differs from the book, and why:

- **`Commit` returns the events.** The book's bus asks the unit of work for them afterwards. This way
  events from a change that was rolled back cannot leak out. It should suit Rust, where `commit`
  already consumes the unit of work.
- **`POST /allocate` still answers 201 with a batch reference**, or 400 when out of stock. The book
  moves to 202 and no body, but the HTTP contract is shared with the other backends.
- **There is no separate read-model table.** The book keeps one up to date with `Allocated` and
  `Deallocated` handlers. Rust and Java write to the same database and don't raise events yet, so
  their orders would be missing from it. It becomes possible once all three do.

As in the book, the bus runs in the same process and keeps its queue in memory, so a crash between
two transactions loses the events in between. Redis pub/sub does not store messages either.

## Run it

```bash
go run ./cmd/allocation                              # in-memory store on :8080, events logged
```

With `docker compose up --build` in the repo root, email arrives at <http://localhost:8025>. To try the flow above:

```bash
docker compose exec redis redis-cli subscribe line_allocated       # in one terminal
docker compose exec redis redis-cli publish change_batch_quantity '{"batchref":"batch-001","qty":5}'
```

Settings: `STORE` and the `PG*` variables as for the other backends, plus `REDIS_ADDR` and
`SMTP_ADDR` (both `host:port`; if unset, what would be sent is logged).

## Test it

```bash
go test ./...                                        # no services needed

# With docker compose running, also test against real Postgres and Redis. The Postgres tests create
# their own temporary databases.
TEST_REDIS_ADDR=localhost:6380 TEST_POSTGRES=1 \
PGHOST=localhost PGUSER=allocation PGPASSWORD=allocation PGDATABASE=allocation go test ./...
```
