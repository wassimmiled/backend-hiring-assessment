-- +goose Up
-- Support the keyset pagination of GET /ads (ORDER BY created_at DESC, id DESC), with or without an owner filter.
CREATE INDEX ads_created_at_id_idx ON ads (created_at DESC, id DESC);
CREATE INDEX ads_user_created_at_id_idx ON ads (user_id, created_at DESC, id DESC);

-- +goose Down
DROP INDEX ads_user_created_at_id_idx;
DROP INDEX ads_created_at_id_idx;
