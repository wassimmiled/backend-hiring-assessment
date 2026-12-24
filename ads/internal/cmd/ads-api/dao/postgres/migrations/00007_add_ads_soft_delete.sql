-- +goose Up
-- A deleted ad is hidden, not destroyed: it can be restored or audited until the purge job removes it for good.
ALTER TABLE ads
    ADD COLUMN updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ADD COLUMN deleted_at TIMESTAMPTZ;

CREATE INDEX ads_deleted_at_idx ON ads (deleted_at) WHERE deleted_at IS NOT NULL;

-- +goose Down
DROP INDEX ads_deleted_at_idx;

ALTER TABLE ads
    DROP COLUMN deleted_at,
    DROP COLUMN updated_at;
