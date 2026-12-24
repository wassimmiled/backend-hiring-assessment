-- +goose Up
-- One row per ad published through POST /ads, used to enforce the publication quota. It is a log separate from `ads`:
-- deleting an ad must not give its quota back, and bulk imports do not count.
CREATE TABLE ad_publications (
    id           BIGSERIAL   PRIMARY KEY,
    user_id      UUID        NOT NULL,
    published_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX ad_publications_user_published_at_idx ON ad_publications (user_id, published_at);

-- +goose Down
DROP TABLE ad_publications;
