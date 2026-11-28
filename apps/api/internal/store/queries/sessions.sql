-- name: CreateSession :one
-- ip_address is passed as text; an empty string is stored as NULL.
INSERT INTO user_sessions (user_id, token_hash, ip_address, user_agent, expires_at)
VALUES (
    sqlc.arg(user_id),
    sqlc.arg(token_hash),
    NULLIF(sqlc.arg(ip_address)::text, '')::inet,
    sqlc.narg(user_agent),
    sqlc.arg(expires_at)
)
RETURNING id;

-- name: GetActiveSession :one
SELECT id, user_id, expires_at
FROM user_sessions
WHERE token_hash = $1
  AND revoked_at IS NULL
  AND expires_at > now();

-- name: RevokeSession :exec
UPDATE user_sessions
SET revoked_at = now()
WHERE token_hash = $1
  AND revoked_at IS NULL;
