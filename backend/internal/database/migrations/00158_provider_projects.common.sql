-- +goose Up
CREATE TABLE provider_projects (
    provider_id TEXT NOT NULL REFERENCES providers(id) ON DELETE CASCADE,
    path TEXT NOT NULL,
    PRIMARY KEY (provider_id, path)
);

-- +goose Down
DROP TABLE provider_projects;
