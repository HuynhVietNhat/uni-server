-- name: ListServers :many
SELECT
    s.id, s.name, s.status, s.can_build, s.hostname, s.ip_address,
    s.os_name, s.architecture, s.docker_version, s.created_at, s.updated_at,
    a.id AS agent_id,
    a.version AS agent_version,
    a.last_seen_at AS agent_last_seen_at,
    a.certificate_expires_at AS agent_certificate_expires_at,
    a.revoked_at AS agent_revoked_at
FROM servers s
LEFT JOIN agents a ON a.server_id = s.id
WHERE s.organization_id = sqlc.arg(organization_id)
ORDER BY lower(s.name), s.id
LIMIT sqlc.arg(row_limit) OFFSET sqlc.arg(row_offset);

-- name: GetServer :one
SELECT
    s.id, s.name, s.status, s.can_build, s.hostname, s.ip_address,
    s.os_name, s.architecture, s.docker_version, s.created_at, s.updated_at,
    a.id AS agent_id,
    a.version AS agent_version,
    a.last_seen_at AS agent_last_seen_at,
    a.certificate_expires_at AS agent_certificate_expires_at,
    a.revoked_at AS agent_revoked_at
FROM servers s
LEFT JOIN agents a ON a.server_id = s.id
WHERE s.id = sqlc.arg(id) AND s.organization_id = sqlc.arg(organization_id);

-- name: CreateServer :one
INSERT INTO servers (organization_id, name, connection_mode, can_build)
VALUES ($1, $2, $3, $4)
RETURNING id;

-- name: UpdateServer :execrows
UPDATE servers
SET name = sqlc.arg(name), can_build = sqlc.arg(can_build), updated_at = now()
WHERE id = sqlc.arg(id) AND organization_id = sqlc.arg(organization_id);

-- name: DeleteServer :execrows
DELETE FROM servers
WHERE id = $1 AND organization_id = $2;
