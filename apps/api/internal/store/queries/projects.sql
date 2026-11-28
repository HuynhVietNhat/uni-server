-- name: ListProjects :many
SELECT * FROM projects
WHERE organization_id = sqlc.arg(organization_id)
ORDER BY lower(name), id
LIMIT sqlc.arg(row_limit) OFFSET sqlc.arg(row_offset);

-- name: GetProject :one
SELECT * FROM projects
WHERE id = $1 AND organization_id = $2;

-- name: CreateProject :one
INSERT INTO projects (organization_id, name, slug, description)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: UpdateProject :one
UPDATE projects
SET name = sqlc.arg(name), description = sqlc.narg(description)
WHERE id = sqlc.arg(id) AND organization_id = sqlc.arg(organization_id)
RETURNING *;

-- name: DeleteProject :execrows
DELETE FROM projects
WHERE id = $1 AND organization_id = $2;

-- name: DeleteRoleBindingsForResource :exec
-- role_bindings.resource_id has no foreign key, so bindings are removed
-- explicitly when their resource is deleted.
DELETE FROM role_bindings
WHERE resource_type = $1 AND resource_id = $2;
