-- +goose Up
CREATE TABLE deliveries (
    delivery_id text PRIMARY KEY,
    event_type text NOT NULL,
    action text,
    repository text,
    sender text,
    received_at timestamptz NOT NULL DEFAULT now(),
    payload jsonb NOT NULL
);

CREATE INDEX deliveries_received_at_idx ON deliveries (received_at DESC);

-- +goose Down
DROP TABLE deliveries;
