-- +goose Up
ALTER TABLE shortened_urls ADD COLUMN user_id TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE shortened_urls DROP COLUMN user_id;
