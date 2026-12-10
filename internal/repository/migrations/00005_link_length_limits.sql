-- +goose Up
ALTER TABLE shortened_urls
    ADD CONSTRAINT shortened_urls_original_url_bytes CHECK (octet_length(original_url) <= 2048);

ALTER TABLE shortened_urls
    ALTER COLUMN short_id TYPE VARCHAR(15),
    ALTER COLUMN original_url TYPE VARCHAR(2048);

-- +goose Down
ALTER TABLE shortened_urls
    DROP CONSTRAINT shortened_urls_original_url_bytes,
    ALTER COLUMN short_id TYPE TEXT,
    ALTER COLUMN original_url TYPE TEXT;
