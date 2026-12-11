-- name: CreateDelivery :exec
INSERT INTO deliveries (delivery_id, event_type, payload) VALUES ($1, $2, $3)
ON CONFLICT (delivery_id) DO NOTHING;

-- name: EnrichDelivery :exec
UPDATE deliveries
SET action = $2, repository = $3, sender = $4
WHERE delivery_id = $1;

-- name: GetDelivery :one
SELECT delivery_id, event_type, action, repository, sender, received_at, jsonb_pretty(payload) AS payload
FROM deliveries
WHERE delivery_id = $1;

-- name: ListDeliveries :many
SELECT delivery_id, event_type, action, repository, sender, received_at
FROM deliveries
WHERE (sqlc.arg(event_type_filter)::text = '' OR event_type = sqlc.arg(event_type_filter))
    AND (sqlc.arg(action_filter)::text = '' OR action = sqlc.arg(action_filter))
    AND (sqlc.arg(repository_filter)::text = '' OR repository = sqlc.arg(repository_filter))
    AND (sqlc.arg(sender_filter)::text = '' OR sender = sqlc.arg(sender_filter))
ORDER BY received_at DESC
LIMIT sqlc.arg(page_limit) OFFSET sqlc.arg(page_offset);

-- name: ListDeliveryEventTypes :many
SELECT DISTINCT event_type FROM deliveries ORDER BY event_type;

-- name: DeleteDeliveriesBefore :execrows
DELETE FROM deliveries WHERE received_at < $1;
