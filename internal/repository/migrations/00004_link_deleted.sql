-- +goose Up
ALTER TABLE shortened_urls ADD COLUMN is_deleted BOOLEAN NOT NULL DEFAULT FALSE;

-- +goose Down
ALTER TABLE shortened_urls DROP COLUMN is_deleted;
