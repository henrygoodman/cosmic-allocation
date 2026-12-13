-- Shared schema: both backends read and write the same tables, so either can serve the same data.
-- Plain SQL, no ORM. Mounted into the Postgres container's init directory by docker-compose.yml.

CREATE TABLE products (
    sku            TEXT PRIMARY KEY,
    version_number INTEGER NOT NULL DEFAULT 0      -- optimistic concurrency token (Cosmic Python ch. 7)
);

CREATE TABLE batches (
    id                 SERIAL PRIMARY KEY,
    reference          TEXT    NOT NULL UNIQUE,
    sku                TEXT    NOT NULL REFERENCES products (sku),
    purchased_quantity INTEGER NOT NULL CHECK (purchased_quantity >= 0),
    eta                DATE                                       -- NULL = already in the warehouse
);

CREATE TABLE allocations (
    batch_id INTEGER NOT NULL REFERENCES batches (id) ON DELETE CASCADE,
    orderid  TEXT    NOT NULL,
    sku      TEXT    NOT NULL,
    qty      INTEGER NOT NULL CHECK (qty > 0),
    PRIMARY KEY (batch_id, orderid, sku)
);
