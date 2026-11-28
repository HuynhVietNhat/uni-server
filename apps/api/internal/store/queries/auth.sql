-- name: LockSetup :exec
-- Serializes concurrent setup requests until the transaction ends.
SELECT pg_advisory_xact_lock(727274);

-- name: CountUsers :one
SELECT count(*) FROM users;

-- name: CreateOrganization :one
INSERT INTO organizations (name, slug)
VALUES ($1, $2)
RETURNING *;

-- name: CreateUser :one
INSERT INTO users (email, password_hash, display_name)
VALUES ($1, $2, $3)
RETURNING *;

-- name: AddOrganizationMember :exec
INSERT INTO organization_members (organization_id, user_id, role)
VALUES ($1, $2, $3);

-- name: GetUserByEmail :one
SELECT * FROM users
WHERE email = $1;

-- name: GetUserByID :one
SELECT * FROM users
WHERE id = $1;

-- name: TouchUserLastLogin :exec
UPDATE users
SET last_login_at = now()
WHERE id = $1;

-- name: GetPrimaryMembership :one
SELECT
    o.id AS organization_id,
    o.name AS organization_name,
    o.slug AS organization_slug,
    m.role
FROM organization_members m
JOIN organizations o ON o.id = m.organization_id
WHERE m.user_id = $1
ORDER BY m.created_at
LIMIT 1;
