-- +goose Up
CREATE TABLE app_metadata (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
);

INSERT INTO app_metadata (key, value) VALUES ('sukamoto.db', 'SUKAMOTO.db');

-- +goose Down
DROP TABLE IF EXISTS app_metadata;
