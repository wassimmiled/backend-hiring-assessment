-- +goose Up
-- Remembers the result of a bulk import so that replaying it with the same idempotency key does not create the ads twice.
CREATE TABLE import_batches (
    user_id         UUID        NOT NULL,
    idempotency_key TEXT        NOT NULL,
    request_hash    TEXT        NOT NULL,
    ad_ids          JSONB       NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, idempotency_key)
);

-- +goose Down
DROP TABLE import_batches;
