-- Docker version reported by the Agent (S4); shown by the dashboard.
ALTER TABLE servers ADD COLUMN docker_version VARCHAR(50);

-- Server names are unique per organization, ignoring case.
CREATE UNIQUE INDEX uq_servers_organization_name
ON servers (organization_id, lower(name));
