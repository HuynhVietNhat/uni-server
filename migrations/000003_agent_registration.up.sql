-- Host facts reported by the Agent at registration (spec 7.2).
ALTER TABLE servers ADD COLUMN machine_id VARCHAR(64);

-- The Agent Gateway looks up the Agent of every connection by certificate
-- serial (spec 7.2): the serial must be the current one and not revoked.
CREATE INDEX idx_agents_certificate_serial ON agents (certificate_serial);

-- Unused registration tokens of a server are revoked when a new one is issued.
CREATE INDEX idx_agent_registration_tokens_server ON agent_registration_tokens (server_id)
WHERE used_at IS NULL AND revoked_at IS NULL;
