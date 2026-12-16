-- +goose Up
CREATE INDEX shortened_urls_user_id_idx ON shortened_urls (user_id);

-- +goose Down
DROP INDEX shortened_urls_user_id_idx;
