CREATE TABLE IF NOT EXISTS users (
    id            BIGSERIAL PRIMARY KEY,
    username      TEXT UNIQUE NOT NULL,
    password_hash TEXT NOT NULL,
    role          TEXT NOT NULL CHECK (role IN ('waiter','storekeeper','admin')),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);