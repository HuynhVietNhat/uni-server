-- name: RevokeUnusedRegistrationTokens :exec
-- Only the most recent install command of a server stays valid.
UPDATE agent_registration_tokens
SET revoked_at = now()
WHERE server_id = $1 AND used_at IS NULL AND revoked_at IS NULL;

-- name: CreateRegistrationToken :exec
INSERT INTO agent_registration_tokens (server_id, token_hash, created_by, expires_at)
VALUES ($1, $2, $3, $4);

-- name: ConsumeRegistrationToken :one
-- Marks a valid token as used and returns its server. A token that is
-- unknown, used, revoked, or expired returns no row (spec 7.2: single-use,
-- short expiry, revocable).
UPDATE agent_registration_tokens t
SET used_at = now()
FROM servers s
WHERE t.token_hash = sqlc.arg(token_hash)
  AND t.used_at IS NULL
  AND t.revoked_at IS NULL
  AND t.expires_at > now()
  AND s.id = t.server_id
RETURNING t.server_id, t.created_by, s.organization_id;

-- name: DeleteRegistrationTokensForServer :exec
DELETE FROM agent_registration_tokens
WHERE server_id = $1;

-- name: UpsertAgent :one
-- Registering again (for example after a revocation) replaces the previous
-- certificate and clears the revocation.
INSERT INTO agents (server_id, version, certificate_serial, certificate_expires_at, status)
VALUES (sqlc.arg(server_id), sqlc.narg(version), sqlc.arg(certificate_serial), sqlc.arg(certificate_expires_at), 'OFFLINE')
ON CONFLICT (server_id) DO UPDATE
SET version = EXCLUDED.version,
    certificate_serial = EXCLUDED.certificate_serial,
    certificate_expires_at = EXCLUDED.certificate_expires_at,
    status = 'OFFLINE',
    revoked_at = NULL,
    last_seen_at = NULL,
    registered_at = now()
RETURNING id;

-- name: GetAgentForConnection :one
-- The Agent and server behind a client certificate.
SELECT a.id, a.server_id, a.certificate_serial, a.revoked_at, s.organization_id
FROM agents a
JOIN servers s ON s.id = a.server_id
WHERE a.server_id = $1;

-- name: RenewAgentCertificate :execrows
-- Only the holder of the current, unrevoked certificate can renew it.
UPDATE agents
SET certificate_serial = sqlc.arg(new_serial),
    certificate_expires_at = sqlc.arg(certificate_expires_at)
WHERE server_id = sqlc.arg(server_id)
  AND certificate_serial = sqlc.arg(current_serial)
  AND revoked_at IS NULL;

-- name: MarkAgentConnected :exec
UPDATE agents
SET status = 'ONLINE', version = sqlc.narg(version), last_seen_at = now()
WHERE id = sqlc.arg(id) AND revoked_at IS NULL;

-- name: TouchAgent :exec
UPDATE agents
SET last_seen_at = now()
WHERE id = $1 AND revoked_at IS NULL;

-- name: MarkAgentDisconnected :exec
UPDATE agents
SET status = 'OFFLINE'
WHERE id = $1;

-- name: GetAgent :one
SELECT a.id, a.server_id, a.revoked_at
FROM agents a
JOIN servers s ON s.id = a.server_id
WHERE a.id = sqlc.arg(id) AND s.organization_id = sqlc.arg(organization_id);

-- name: RevokeAgent :exec
UPDATE agents
SET revoked_at = now(), status = 'OFFLINE'
WHERE id = $1 AND revoked_at IS NULL;

-- name: DeleteAgentForServer :exec
DELETE FROM agents
WHERE server_id = $1;
