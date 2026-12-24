-- +goose Up
-- Support the listing sorted by price (both directions: an index is read backwards for free).
CREATE INDEX ads_price_id_idx ON ads (price_cents, id) WHERE deleted_at IS NULL;

-- +goose Down
DROP INDEX ads_price_id_idx;
