-- Initial schema (spec section 5).
-- Primary keys default to gen_random_uuid(), built into PostgreSQL 13+.

-- ---------------------------------------------------------------------------
-- Identity & organization (spec 5.1)
-- ---------------------------------------------------------------------------

CREATE TABLE organizations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(150) NOT NULL,
    slug VARCHAR(100) NOT NULL UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email VARCHAR(255) NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    display_name VARCHAR(150),
    status VARCHAR(30) NOT NULL DEFAULT 'ACTIVE',
    last_login_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT users_email_lowercase CHECK (email = lower(email))
);

CREATE TABLE organization_members (
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role VARCHAR(30) NOT NULL CHECK (role IN ('OWNER', 'ADMIN', 'DEVELOPER', 'OPERATOR', 'VIEWER')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (organization_id, user_id)
);

CREATE TABLE teams (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id),
    name VARCHAR(150) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE team_members (
    team_id UUID NOT NULL REFERENCES teams(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    PRIMARY KEY (team_id, user_id)
);

CREATE TABLE role_bindings (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id),
    subject_type VARCHAR(20) NOT NULL CHECK (subject_type IN ('USER', 'TEAM')),
    subject_id UUID NOT NULL,
    role VARCHAR(30) NOT NULL CHECK (role IN ('OWNER', 'ADMIN', 'DEVELOPER', 'OPERATOR', 'VIEWER')),
    resource_type VARCHAR(30) NOT NULL CHECK (resource_type IN ('PROJECT', 'APPLICATION', 'ENVIRONMENT', 'SERVER')),
    resource_id UUID NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (subject_type, subject_id, resource_type, resource_id)
);

CREATE INDEX idx_role_bindings_subject ON role_bindings (subject_type, subject_id);

CREATE TABLE user_sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash TEXT NOT NULL UNIQUE,
    ip_address INET,
    user_agent TEXT,
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_user_sessions_user ON user_sessions (user_id);

-- P1
CREATE TABLE api_tokens (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id),
    name VARCHAR(150) NOT NULL,
    token_hash TEXT NOT NULL UNIQUE,
    scopes JSONB NOT NULL,
    created_by UUID REFERENCES users(id),
    expires_at TIMESTAMPTZ,
    last_used_at TIMESTAMPTZ,
    revoked_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ---------------------------------------------------------------------------
-- VPS & Agent (spec 5.2)
-- ---------------------------------------------------------------------------

CREATE TABLE servers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id),
    name VARCHAR(150) NOT NULL,
    hostname VARCHAR(255),
    ip_address VARCHAR(100),
    ssh_port INTEGER DEFAULT 22,
    connection_mode VARCHAR(20) NOT NULL CHECK (connection_mode IN ('AGENT', 'SSH')),
    os_name VARCHAR(100),
    architecture VARCHAR(50),
    ssh_host_key_fingerprint TEXT,
    can_build BOOLEAN NOT NULL DEFAULT FALSE,
    status VARCHAR(30) NOT NULL DEFAULT 'PENDING',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_servers_org_status ON servers (organization_id, status);

CREATE TABLE agents (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    server_id UUID NOT NULL UNIQUE REFERENCES servers(id),
    version VARCHAR(50),
    certificate_serial VARCHAR(255),
    status VARCHAR(30) NOT NULL DEFAULT 'OFFLINE',
    last_seen_at TIMESTAMPTZ,
    certificate_expires_at TIMESTAMPTZ,
    revoked_at TIMESTAMPTZ,
    registered_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE agent_registration_tokens (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    server_id UUID NOT NULL REFERENCES servers(id),
    token_hash TEXT NOT NULL UNIQUE,
    created_by UUID REFERENCES users(id),
    expires_at TIMESTAMPTZ NOT NULL,
    used_at TIMESTAMPTZ,
    revoked_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Used by SSH mode (P1)
CREATE TABLE server_credentials (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    server_id UUID NOT NULL REFERENCES servers(id),
    credential_type VARCHAR(30) NOT NULL CHECK (credential_type IN ('SSH_PRIVATE_KEY', 'SSH_PASSWORD')),
    encrypted_payload BYTEA NOT NULL,
    key_version VARCHAR(50) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ---------------------------------------------------------------------------
-- Projects & applications (spec 5.3)
-- ---------------------------------------------------------------------------

CREATE TABLE projects (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id),
    name VARCHAR(150) NOT NULL,
    slug VARCHAR(150) NOT NULL,
    description TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (organization_id, slug)
);

CREATE TABLE repositories (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id),
    provider VARCHAR(30) NOT NULL,
    repository_url TEXT NOT NULL,
    encrypted_access_token BYTEA,
    key_version VARCHAR(50),
    default_branch VARCHAR(150),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE registries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id),
    name VARCHAR(150) NOT NULL,
    url TEXT NOT NULL,
    username VARCHAR(255),
    encrypted_password BYTEA,
    key_version VARCHAR(50),
    is_bundled BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE applications (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id UUID NOT NULL REFERENCES projects(id),
    repository_id UUID REFERENCES repositories(id),
    registry_id UUID REFERENCES registries(id),
    name VARCHAR(150) NOT NULL,
    slug VARCHAR(150) NOT NULL,
    source_type VARCHAR(30) NOT NULL CHECK (source_type IN ('GIT', 'IMAGE', 'COMPOSE_FILE')),
    deployment_type VARCHAR(30) NOT NULL CHECK (deployment_type IN ('DOCKERFILE', 'DOCKER_COMPOSE')),
    dockerfile_path TEXT,
    compose_path TEXT,
    build_context TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (project_id, slug)
);

CREATE TABLE environments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    application_id UUID NOT NULL REFERENCES applications(id),
    name VARCHAR(100) NOT NULL,
    slug VARCHAR(100) NOT NULL,
    deployment_branch VARCHAR(150),
    status VARCHAR(30) NOT NULL DEFAULT 'ACTIVE',
    default_strategy VARCHAR(30) NOT NULL DEFAULT 'RECREATE'
        CHECK (default_strategy IN ('RECREATE', 'START_FIRST', 'ROLLING', 'BLUE_GREEN')),
    pre_deploy_command TEXT,
    auto_rollback BOOLEAN NOT NULL DEFAULT TRUE,
    is_protected BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (application_id, slug)
);

CREATE TABLE deployment_targets (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    environment_id UUID NOT NULL REFERENCES environments(id),
    server_id UUID NOT NULL REFERENCES servers(id),
    deployment_order INTEGER DEFAULT 0,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (environment_id, server_id)
);

-- ---------------------------------------------------------------------------
-- Environment variables (spec 5.4)
-- ---------------------------------------------------------------------------

CREATE TABLE environment_variables (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    environment_id UUID NOT NULL REFERENCES environments(id),
    key VARCHAR(255) NOT NULL,
    encrypted_value BYTEA NOT NULL,
    key_version VARCHAR(50) NOT NULL,
    is_secret BOOLEAN NOT NULL DEFAULT TRUE,
    kind VARCHAR(20) NOT NULL DEFAULT 'RUNTIME' CHECK (kind IN ('RUNTIME', 'BUILD_ARG', 'BUILD_SECRET')),
    version INTEGER NOT NULL DEFAULT 1,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (environment_id, key),
    CONSTRAINT environment_variables_secret_not_build_arg CHECK (NOT (is_secret AND kind = 'BUILD_ARG'))
);

-- ---------------------------------------------------------------------------
-- Builds, releases & deployments (spec 5.5)
-- ---------------------------------------------------------------------------

CREATE TABLE builds (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    application_id UUID NOT NULL REFERENCES applications(id),
    source_commit VARCHAR(100),
    source_branch VARCHAR(150),
    dockerfile_path TEXT,
    build_context TEXT,
    builder_server_id UUID REFERENCES servers(id),
    image_repository TEXT,
    image_tag TEXT,
    image_digest TEXT,
    status VARCHAR(30) NOT NULL,
    build_logs_reference TEXT,
    started_at TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_builds_application_created ON builds (application_id, created_at DESC);

CREATE TABLE releases (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    application_id UUID NOT NULL REFERENCES applications(id),
    version BIGINT NOT NULL,
    build_id UUID REFERENCES builds(id),
    compose_snapshot JSONB,
    config_snapshot JSONB,
    source_commit VARCHAR(100),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (application_id, version)
);

-- One row per service. Dockerfile applications have exactly one row.
CREATE TABLE release_images (
    release_id UUID NOT NULL REFERENCES releases(id),
    service_name VARCHAR(150) NOT NULL,
    image_repository TEXT NOT NULL,
    image_digest TEXT NOT NULL,
    PRIMARY KEY (release_id, service_name)
);

CREATE TABLE deployments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    application_id UUID NOT NULL REFERENCES applications(id),
    environment_id UUID NOT NULL REFERENCES environments(id),
    release_id UUID REFERENCES releases(id),
    build_id UUID REFERENCES builds(id),
    status VARCHAR(30) NOT NULL,
    strategy VARCHAR(30) NOT NULL DEFAULT 'RECREATE'
        CHECK (strategy IN ('RECREATE', 'START_FIRST', 'ROLLING', 'BLUE_GREEN')),
    trigger_type VARCHAR(30) NOT NULL CHECK (trigger_type IN ('MANUAL', 'GIT_WEBHOOK', 'ROLLBACK', 'API')),
    trigger_reference VARCHAR(255),
    triggered_by UUID REFERENCES users(id),
    rollback_of_deployment_id UUID REFERENCES deployments(id),
    error_message TEXT,
    started_at TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_deployments_application_created ON deployments (application_id, created_at DESC);

-- At most one active deployment per environment (spec 8.9).
-- ROLLING_BACK is excluded because automatic rollback runs as a separate, linked deployment.
CREATE UNIQUE INDEX uq_deployments_active_per_environment
ON deployments (environment_id)
WHERE status IN ('BUILDING', 'PUSHING_IMAGE', 'PREPARING_TARGETS',
                 'RUNNING_PRE_DEPLOY', 'DEPLOYING', 'HEALTH_CHECKING');

CREATE TABLE deployment_targets_execution (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    deployment_id UUID NOT NULL REFERENCES deployments(id),
    server_id UUID NOT NULL REFERENCES servers(id),
    status VARCHAR(30) NOT NULL,
    operation_id UUID,
    started_at TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,
    error_message TEXT,
    UNIQUE (deployment_id, server_id)
);

CREATE TABLE deployment_logs (
    id BIGSERIAL PRIMARY KEY,
    deployment_id UUID NOT NULL REFERENCES deployments(id),
    target_server_id UUID REFERENCES servers(id),
    sequence_number BIGINT NOT NULL,
    timestamp TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    level VARCHAR(20) NOT NULL,
    message TEXT NOT NULL
);

CREATE INDEX idx_deployment_logs_sequence ON deployment_logs (deployment_id, sequence_number);

-- ---------------------------------------------------------------------------
-- Runtime & domains (spec 5.6)
-- ---------------------------------------------------------------------------

CREATE TABLE runtime_services (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    application_id UUID NOT NULL REFERENCES applications(id),
    environment_id UUID NOT NULL REFERENCES environments(id),
    server_id UUID NOT NULL REFERENCES servers(id),
    release_id UUID REFERENCES releases(id),
    service_name VARCHAR(150) NOT NULL,
    container_id VARCHAR(255),
    status VARCHAR(30),
    health_status VARCHAR(30),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_runtime_services_server_status ON runtime_services (server_id, status);

CREATE TABLE domains (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    application_id UUID NOT NULL REFERENCES applications(id),
    environment_id UUID NOT NULL REFERENCES environments(id),
    hostname VARCHAR(255) NOT NULL UNIQUE,
    service_name VARCHAR(150) NOT NULL,
    internal_port INTEGER NOT NULL,
    challenge_type VARCHAR(20) NOT NULL DEFAULT 'HTTP01' CHECK (challenge_type IN ('HTTP01', 'DNS01')),
    tls_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    certificate_status VARCHAR(30),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ---------------------------------------------------------------------------
-- Audit (spec 5.7, 12.8)
-- Background jobs use River's own tables, created by River's migrations.
-- ---------------------------------------------------------------------------

CREATE TABLE audit_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id),
    actor_id UUID REFERENCES users(id),
    action VARCHAR(100) NOT NULL,
    resource_type VARCHAR(100) NOT NULL,
    resource_id UUID,
    metadata JSONB,
    ip_address INET,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_audit_events_org_created ON audit_events (organization_id, created_at DESC);

-- Append-only: reject UPDATE, DELETE, and TRUNCATE even for the table owner.
-- Production installations additionally grant the application role only INSERT and SELECT.
CREATE FUNCTION audit_events_append_only() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'audit_events is append-only';
END;
$$;

CREATE TRIGGER audit_events_no_update_delete
BEFORE UPDATE OR DELETE ON audit_events
FOR EACH ROW EXECUTE FUNCTION audit_events_append_only();

CREATE TRIGGER audit_events_no_truncate
BEFORE TRUNCATE ON audit_events
FOR EACH STATEMENT EXECUTE FUNCTION audit_events_append_only();
