DROP INDEX IF EXISTS uq_servers_organization_name;
ALTER TABLE servers DROP COLUMN IF EXISTS docker_version;
