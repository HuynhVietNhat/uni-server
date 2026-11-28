# Migrations

Database migrations for PostgreSQL, applied with [golang-migrate](https://github.com/golang-migrate/migrate).

- File names: `NNNNNN_description.up.sql` and `NNNNNN_description.down.sql` (sequential numbering).
- Create a pair: `make migrate-new name=create_users`.
- Apply: `make migrate-up`. Roll back one step: `make migrate-down`.
- River manages its own tables with its own migrations; do not add a custom jobs table (spec 5.7).

The first migration creates the schema from spec section 5.
