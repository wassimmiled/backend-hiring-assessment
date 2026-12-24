-- +goose Up
-- The API validates ads, the database refuses what the API would never write: another client or a future bug cannot store garbage.
ALTER TABLE ads
    ADD CONSTRAINT ads_price_non_negative CHECK (price_cents >= 0),
    ADD CONSTRAINT ads_title_length CHECK (char_length(title) BETWEEN 1 AND 100),
    ADD CONSTRAINT ads_photo_url_length CHECK (char_length(photo_url) <= 2048);

-- +goose Down
ALTER TABLE ads
    DROP CONSTRAINT ads_price_non_negative,
    DROP CONSTRAINT ads_title_length,
    DROP CONSTRAINT ads_photo_url_length;
