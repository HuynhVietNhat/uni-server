-- name: InsertAuditEvent :exec
-- ip_address is passed as text; an empty string is stored as NULL.
INSERT INTO audit_events (organization_id, actor_id, action, resource_type, resource_id, metadata, ip_address)
VALUES (
    sqlc.arg(organization_id),
    sqlc.narg(actor_id),
    sqlc.arg(action),
    sqlc.arg(resource_type),
    sqlc.narg(resource_id),
    sqlc.arg(metadata),
    NULLIF(sqlc.arg(ip_address)::text, '')::inet
);
