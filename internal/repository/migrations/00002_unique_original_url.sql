-- +goose Up
ALTER TABLE shortened_urls ADD COLUMN canonical BOOLEAN NOT NULL DEFAULT TRUE;

-- Preserve existing short links and use the oldest one for new requests.
UPDATE shortened_urls
SET canonical = FALSE
WHERE sequence IN (
    SELECT sequence
    FROM (
        SELECT sequence, ROW_NUMBER() OVER (PARTITION BY original_url ORDER BY sequence) AS position
        FROM shortened_urls
    ) AS ranked
    WHERE position > 1
);

CREATE UNIQUE INDEX shortened_urls_original_url_unique
    ON shortened_urls (original_url) WHERE canonical;

-- +goose Down
DROP INDEX shortened_urls_original_url_unique;
ALTER TABLE shortened_urls DROP COLUMN canonical;
