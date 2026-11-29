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

-- name: UpdateServerFacts :exec
-- Host facts reported by the Agent when it registers or connects.
UPDATE servers
SET hostname = sqlc.narg(hostname),
    ip_address = sqlc.narg(ip_address),
    os_name = sqlc.narg(os_name),
    architecture = sqlc.narg(architecture),
    docker_version = sqlc.narg(docker_version),
    machine_id = sqlc.narg(machine_id),
    updated_at = now()
WHERE id = sqlc.arg(id);

-- name: SetServerStatus :exec
UPDATE servers
SET status = sqlc.arg(status), updated_at = now()
WHERE id = sqlc.arg(id);

-- name: MarkStaleServersOffline :many
-- Servers whose Agent missed its heartbeats (spec 7.7).
UPDATE servers s
SET status = 'OFFLINE', updated_at = now()
FROM agents a
WHERE a.server_id = s.id
  AND s.status = 'ONLINE'
  AND (a.last_seen_at IS NULL OR a.last_seen_at < sqlc.arg(seen_before))
RETURNING s.id;
