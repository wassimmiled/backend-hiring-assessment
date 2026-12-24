-- +goose Up
-- Make the substring search on titles (ILIKE '%...%') use an index instead of scanning the whole table.
CREATE EXTENSION IF NOT EXISTS pg_trgm;

CREATE INDEX ads_title_trgm_idx ON ads USING gin (title gin_trgm_ops);

-- +goose Down
DROP INDEX ads_title_trgm_idx;
