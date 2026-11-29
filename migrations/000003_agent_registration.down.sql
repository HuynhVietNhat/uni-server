DROP INDEX IF EXISTS idx_agent_registration_tokens_server;
DROP INDEX IF EXISTS idx_agents_certificate_serial;
ALTER TABLE servers DROP COLUMN IF EXISTS machine_id;
