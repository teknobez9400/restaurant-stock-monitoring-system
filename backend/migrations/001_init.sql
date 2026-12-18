CREATE TABLE IF NOT EXISTS products (
    id                TEXT PRIMARY KEY,
    name              TEXT NOT NULL,
    shelf_life_hours  INT  NOT NULL DEFAULT 72
);

CREATE TABLE IF NOT EXISTS dishes (
    id    TEXT PRIMARY KEY,
    name  TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS dish_items (
    dish_id     TEXT NOT NULL REFERENCES dishes(id) ON DELETE CASCADE,
    product_id  TEXT NOT NULL REFERENCES products(id),
    quantity    DOUBLE PRECISION NOT NULL,
    PRIMARY KEY (dish_id, product_id)
);

CREATE TABLE IF NOT EXISTS batches (
    id           BIGSERIAL PRIMARY KEY,
    product_id   TEXT NOT NULL REFERENCES products(id),
    quantity     DOUBLE PRECISION NOT NULL CHECK (quantity >= 0),
    received_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at   TIMESTAMPTZ NOT NULL,
    supplier     TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_batches_product_exp ON batches(product_id, expires_at);
CREATE INDEX IF NOT EXISTS idx_batches_exp ON batches(expires_at) WHERE quantity > 0;

CREATE TABLE IF NOT EXISTS supplies (
    id          BIGSERIAL PRIMARY KEY,
    supplier    TEXT NOT NULL,
    received_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    lines_json  JSONB NOT NULL
);

CREATE TABLE IF NOT EXISTS orders (
    id         BIGSERIAL PRIMARY KEY,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    status     TEXT NOT NULL,
    reason     TEXT NOT NULL DEFAULT '',
    items_json JSONB NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_orders_created ON orders(created_at DESC);

CREATE TABLE IF NOT EXISTS writeoffs (
    id         BIGSERIAL PRIMARY KEY,
    product_id TEXT NOT NULL,
    quantity   DOUBLE PRECISION NOT NULL,
    reason     TEXT NOT NULL,
    order_id   BIGINT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_writeoffs_product ON writeoffs(product_id);