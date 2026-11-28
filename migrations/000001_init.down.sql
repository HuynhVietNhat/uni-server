-- Reverts 000001_init.up.sql. Tables are dropped children first.

DROP TABLE IF EXISTS audit_events;
DROP FUNCTION IF EXISTS audit_events_append_only();

DROP TABLE IF EXISTS domains;
DROP TABLE IF EXISTS runtime_services;

DROP TABLE IF EXISTS deployment_logs;
DROP TABLE IF EXISTS deployment_targets_execution;
DROP TABLE IF EXISTS deployments;
DROP TABLE IF EXISTS release_images;
DROP TABLE IF EXISTS releases;
DROP TABLE IF EXISTS builds;

DROP TABLE IF EXISTS environment_variables;

DROP TABLE IF EXISTS deployment_targets;
DROP TABLE IF EXISTS environments;
DROP TABLE IF EXISTS applications;
DROP TABLE IF EXISTS registries;
DROP TABLE IF EXISTS repositories;
DROP TABLE IF EXISTS projects;

DROP TABLE IF EXISTS server_credentials;
DROP TABLE IF EXISTS agent_registration_tokens;
DROP TABLE IF EXISTS agents;
DROP TABLE IF EXISTS servers;

DROP TABLE IF EXISTS api_tokens;
DROP TABLE IF EXISTS user_sessions;
DROP TABLE IF EXISTS role_bindings;
DROP TABLE IF EXISTS team_members;
DROP TABLE IF EXISTS teams;
DROP TABLE IF EXISTS organization_members;
DROP TABLE IF EXISTS users;
DROP TABLE IF EXISTS organizations;
