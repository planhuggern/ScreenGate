-- +goose Up
CREATE TABLE client_logs (
    device TEXT NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
    day TEXT NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('client', 'crash')),
    content BLOB NOT NULL,
    PRIMARY KEY (device, day, kind)
);
CREATE INDEX client_logs_day ON client_logs(day);

-- +goose Down
DROP TABLE client_logs;
