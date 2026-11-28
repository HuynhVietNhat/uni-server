# Unified Server — Technical Specification

**Product:** Unified Server  
**Category:** Self-hosted Multi-VPS Application Deployment Platform  
**License:** Apache-2.0 (proposed)  
**Status:** Technical Design / MVP Specification  
**Revision:** v3.2 — 2026-11-25 (see Appendix A)  
**Architecture:** Modular Monolith + Outbound VPS Agent (agentless SSH fallback in P1)  
**Deployment Model:** Dockerfile + Docker Compose  
**Infrastructure Scope:** Multiple independent VPS servers

---

# 1. Product Overview

## 1.1. Vision

Unified Server is an open-source, self-hosted platform that enables developers to deploy and operate applications across multiple VPS servers without manually managing SSH connections, Docker commands, deployment scripts, or infrastructure configuration.

The platform provides a centralized control plane for:

- Connecting and managing multiple VPS servers.
- Connecting Git repositories.
- Building Docker images from source code.
- Deploying applications using Dockerfile or Docker Compose.
- Managing application environments and secrets.
- Managing domains, reverse proxies, and SSL certificates.
- Monitoring applications, containers, and VPS resources.
- Tracking deployment history and supporting rollback.
- Managing users, teams, permissions, and deployment approvals.

## 1.2. Product Principles

1. Developer-first: application deployment is the primary workflow.
2. Docker-native: Docker Engine and Docker Compose are the initial runtime.
3. Multi-VPS: one Control Plane manages multiple independent VPS servers.
4. Agent-first connectivity: an outbound-only VPS Agent is the primary mode; agentless SSH is a reduced-capability fallback (P1).
5. Self-hosted: the complete platform can run using Docker Compose.
6. Secure by default: no publicly exposed Docker TCP API.
7. Simple architecture: modular monolith, not microservices.
8. Extensible: allow additional deployment providers and runtimes in the future.
9. Defense in depth: deployment policies are enforced by both the Control Plane and the Agent.
10. Workloads outlive the Control Plane: running applications keep serving traffic when the Control Plane or an Agent is unavailable.

## 1.3. Target Users

- Individual developers deploying applications to VPS.
- Small development teams.
- Freelancers managing multiple client environments.
- Small companies running production applications on VPS.
- Self-hosting enthusiasts.

Primary MVP persona: a small team (1–10 developers) deploying stateless web applications and workers to 2–20 VPS, some of which sit behind NAT or strict firewalls.

## 1.4. Out of Scope for MVP

- Kubernetes orchestration.
- Docker Swarm.
- Full cloud infrastructure provisioning.
- Arbitrary public Docker API exposure.
- General-purpose SSH bastion replacement.
- Full CI/CD pipeline builder.
- Distributed databases.
- Multi-region high availability for the Control Plane.
- Advanced service mesh and container networking orchestration.
- Health-aware load balancing across VPS (use DNS records or an external load balancer).
- Private networking between services running on different VPS.
- Compose `build:` sections (Compose applications must reference images in the MVP).
- Running builds on the Control Plane host.

---

# 2. Product Scope

## 2.1. Core Modules

| Module | Responsibility | Priority |
|---|---|---|
| Identity & Access | Users, organization roles, project-level permissions | P0 |
| Security Baseline | Credential and secret encryption, audit log, Agent PKI with a separate certificate signer, signed Agent binaries, operation authorization | P0 |
| VPS Inventory | Server registration and management | P0 |
| Agent Management | Agent registration, mTLS connectivity, heartbeat, certificate renewal, revocation | P0 |
| Project Management | Projects and applications | P0 |
| Git Integration | GitHub repository and webhook integration | P0 |
| Build Engine | Docker image building on builder servers | P0 |
| Image Registry | Bundled OCI registry and external registries | P0 |
| Deployment Engine | Dockerfile and Compose deployment | P0 |
| Environment Management | Variables and secrets | P0 |
| Domain & SSL | Domain routing and certificates | P0 |
| Release Management | Release history and rollback | P0 |
| Application Operations | Logs, restart, stop, redeploy | P0 |
| Monitoring (live) | Current host and container metrics | P0 |
| Teams & Fine-grained Access | Teams, environment- and server-level permissions, protected environments | P1 |
| API Tokens | Scoped tokens for CI and automation | P1 |
| Agentless SSH Mode | Reduced-capability fallback without the Agent | P1 |
| Container Exec | Privileged, audited interactive access to containers | P1 |
| Metrics History & Alerts | Aggregated metrics and basic alerts | P1 |
| Notifications | Email, Discord, Slack, Telegram | P1 |
| Control Plane Backup & Recovery | Database, master key, and CA key backup and restore | P1 |
| Agent Self-update | Signed self-update with automatic rollback | P1 |
| Automation | Scheduled jobs and webhooks | P2 |
| Application Data Backup | Persistent volume backup and restore | P2 |
| Approval Workflow | Production deployment approval | P2 |

P0 = required for the MVP (Phases 0–3, section 16; Definition of Done, section 17).  
P1 = required for the first production release (Phase 4).  
P2 = later enhancements.

This table is the single source of truth for scope. The roadmap and the Definition of Done must not contradict it.

## 2.2. Non-Functional Requirements (MVP targets)

| Area | Target |
|---|---|
| Scale | Up to 50 VPS, 100 applications, 3 concurrent builds, and 50 concurrent dashboard users per installation |
| Control Plane footprint | API + worker + web ≤ 256 MB RAM at idle; the complete stack (including PostgreSQL, Traefik, and the bundled registry) runs on 1 vCPU / 1 GB RAM |
| Agent footprint | ≤ 30 MB RSS and < 1% CPU at idle |
| Agent platforms | Linux amd64 and arm64 with systemd; Ubuntu 22.04/24.04 and Debian 12 supported; RHEL-compatible 9 best effort; no OpenRC/Alpine in the MVP |
| Runtime | Docker Engine 24+ with the Docker Compose v2 plugin |
| Availability | Single Control Plane instance; running applications keep serving traffic while the Control Plane or an Agent is down |
| Retention defaults | Deployment logs 30 days; audit events 1 year; metrics live-only in the MVP (1-minute aggregates for 30 days in P1) |
| Browsers | Latest two versions of Chrome, Firefox, Safari, and Edge |

---

# 3. System Architecture

## 3.1. High-Level Architecture

```text
                         USERS
                           |
                           v
                   React Web Dashboard
                           |
                     REST API / WS
                           |
                           v
                  +-------------------+
                  |   CONTROL PLANE   |
                  |                   |
                  |    Go Backend     |
                  |  Modular Monolith |
                  +-------------------+
                     |       |       |
                     v       v       v
                PostgreSQL  Job    Git Providers
                           Queue    Webhooks
                     |
                     v
                Deployment Engine
                     |
              Agent / SSH Adapter
                     |
          +----------+-----------+
          |          |           |
          v          v           v
       VPS Agent A VPS Agent B SSH VPS C (P1)
          |          |           |
          v          v           v
      Docker API Docker API  Docker API (SSH)
          |          |           |
          v          v           v
       Apps A     Apps B      Apps C
```

Arrows show the direction of control. Agents open the connection themselves (outbound from the VPS); the Control Plane never connects into an Agent VPS.

## 3.2. Architectural Components

### Control Plane

Responsibilities:

- Authentication and authorization.
- VPS and Agent inventory.
- Project and application management.
- Git repository integration.
- Build and deployment orchestration.
- Environment and secret management.
- Deployment state management.
- WebSocket event distribution.
- Audit logging.
- Job scheduling and retry management.
- Agent Gateway: the dedicated mTLS listener for Agents (7.1).
- Operation authorization: every operation sent to an Agent passes the checks in section 12.11.

The Control Plane must not directly execute arbitrary Docker commands from browser requests.

### Certificate Signer

A small separate process (`unified-signer`, built from the same codebase) that holds the Agent CA private key. The API and the database never have the key.

- The API asks the signer to sign a CSR only after it has validated a registration token or the Agent's current certificate.
- The signer only issues client-authentication leaf certificates (30 days, subject bound to the server ID). It cannot issue CA certificates or server certificates.
- The signer rate-limits issuance and logs every certificate it signs.
- The API reaches the signer over a local channel that is not exposed outside the Control Plane host (a Unix socket on a shared volume).

A compromised API can therefore request certificates only for existing servers, at a limited rate and with a log entry for each, but cannot steal the CA key.

### VPS Agent

A single static Go binary (linux/amd64, linux/arm64) installed natively on each managed VPS and supervised by systemd (section 15.3).

Responsibilities:

- Register with the Control Plane.
- Maintain outbound secure connectivity.
- Report host metrics and health.
- Communicate with Docker Engine through its local Unix socket.
- Execute authorized deployment operations.
- Stream container logs and runtime events.
- Perform Dockerfile builds using BuildKit on servers enabled as builders.
- Execute Compose deployments.
- Enforce the local deployment policy independently of the Control Plane.
- Manage Traefik dynamic configuration through the file provider.
- Pull images with per-operation registry credentials without writing them to disk.
- Report operation status and errors.

### Agentless SSH Adapter (P1)

Provides a fallback connection method for servers without the Agent. Not part of the MVP.

Responsibilities:

- Establish SSH connections and validate host keys (trust on first use with fingerprint confirmation by an administrator; block on mismatch).
- Reach the Docker Engine API by running `docker system dial-stdio` over an SSH session, so that the same Engine API code paths are used as in Agent mode.
- Run `docker compose` over SSH for Compose deployments; sync Compose files and generated configuration to `/opt/unified-server/apps/` over SFTP.
- Retrieve basic server information.
- Retrieve logs and container status through polling.

Agentless mode has reduced capabilities and lower security assurance than Agent mode:

- The deployment user must be able to use the Docker daemon, which is root-equivalent. Restricted sudo rules do not reduce this.
- There is no local policy enforcement; policies are enforced by the Control Plane only.
- The VPS must accept inbound SSH from the Control Plane.
- Realtime telemetry and event streaming are limited.

It must never expose unrestricted SSH credentials or a generic command execution endpoint to frontend clients.

## 3.3. Connectivity Models

### Agent Mode

Preferred mode.

```text
Control Plane
      |
      | Outbound HTTPS / WebSocket
      | mTLS
      v
VPS Agent
      |
      v
Docker Engine Unix Socket
      |
      v
Containers
```

Network requirements:

- VPS can establish outbound connections to the Control Plane.
- No inbound public Agent port is required.
- Agent uses a unique certificate and identity.
- Agent only accepts authorized operations.
- The Agent connects to a dedicated Agent endpoint (section 7.1) where the Control Plane terminates mTLS itself; the reverse proxy in front of the Control Plane passes this TLS traffic through without terminating it.
- The Agent opens no listening port on the VPS.

### Agentless Mode (P1)

```text
Control Plane
      |
      | SSH
      v
VPS
      |
      v
Docker CLI / Compose
      |
      v
Containers
```

Requirements:

- SSH port reachable from the Control Plane.
- Dedicated deployment user (not root) in the `docker` group. This is root-equivalent; see section 3.2.
- SSH host key validation.
- No public Docker TCP port.

Agentless mode supports basic deployment and operations, but realtime telemetry and event streaming are limited.

## 3.4. Recommended Technology Stack

| Layer | Technology |
|---|---|
| Frontend | React + TypeScript + Vite |
| UI Components | Tailwind CSS + shadcn/ui |
| Data Fetching | TanStack Query |
| Routing | React Router |
| Forms | React Hook Form + Zod |
| Backend | Go |
| HTTP Framework | Echo (handlers return errors, which keeps the error envelope consistent) |
| Database | PostgreSQL |
| Database Access | sqlc + pgx (explicit SQL matching section 5) |
| Migrations | golang-migrate |
| Background Jobs | River (PostgreSQL-backed job queue) |
| Agent | Go |
| Runtime | Docker Engine API |
| Build | Docker BuildKit |
| Compose | Docker Compose V2 |
| Realtime | WebSocket |
| SSH (P1) | golang.org/x/crypto/ssh |
| Reverse Proxy | Traefik (file provider) |
| TLS | ACME |
| Image Registry | CNCF Distribution (bundled, optional) |
| Deployment | Docker Compose |

Do not introduce Kafka, NATS, Redis, or Kubernetes in the initial MVP.

Use River for PostgreSQL-backed jobs, retries, and scheduling instead of building a custom queue.

---

# 4. Domain Model

## 4.1. Domain Relationships

```text
Organization
  |
  +-- Users
  |
  +-- Teams
  |
  +-- Projects
        |
        +-- Applications
              |
              +-- Environments
              |     |
              |     +-- Environment Variables
              |     +-- Deployment Targets
              |
              +-- Git Repository
              |
              +-- Build Configurations
              |
              +-- Deployments
              |     |
              |     +-- Build
              |     +-- Release
              |     +-- Deployment Logs
              |
              +-- Domains
              |
              +-- Runtime Services
                    |
                    +-- VPS
                          |
                          +-- Agent
                          +-- Docker Resources
```

## 4.2. Main Entities

### Organization

Represents a workspace.

Fields:

- id
- name
- slug
- created_at
- updated_at

MVP can support one default organization while retaining organization-level ownership in the data model.

### User

Represents an authenticated user.

Fields:

- id
- email
- password_hash
- display_name
- status
- last_login_at
- created_at

### Team

Represents a group of users.

Fields:

- id
- organization_id
- name
- description

### VPS

Represents an infrastructure server.

Fields:

- id
- organization_id
- name
- hostname
- ip_address
- ssh_port
- connection_mode
- operating_system
- architecture
- status
- ssh_host_key_fingerprint
- can_build
- created_at
- updated_at

Connection modes:

- AGENT
- SSH (P1)

### Agent

Represents the software running on a VPS.

Fields:

- id
- server_id
- agent_version
- certificate_serial
- certificate_expires_at
- status
- last_seen_at
- registered_at
- revoked_at

### Project

Represents a logical application grouping.

Fields:

- id
- organization_id
- name
- slug
- description

### Application

Represents a deployable application.

Fields:

- id
- project_id
- name
- slug
- source_type
- deployment_type
- repository_id
- created_at

Source types:

- GIT
- IMAGE
- COMPOSE_FILE

Deployment types:

- DOCKERFILE
- DOCKER_COMPOSE

### Environment

Represents an application environment.

Examples:

- Development
- Staging
- Production

Fields:

- id
- application_id
- name
- slug
- deployment_branch
- status
- default_strategy
- pre_deploy_command
- auto_rollback
- is_protected

### Deployment Target

Defines where an application runs.

Fields:

- id
- environment_id
- server_id
- deployment_order
- enabled

A deployment can target one VPS or multiple VPS servers (MVP restrictions in section 8.8).

### Build

Represents a Docker image build operation.

Fields:

- id
- application_id
- source_commit
- source_branch
- build_context
- dockerfile_path
- builder_server_id
- image_repository
- image_tag
- image_digest
- status
- started_at
- completed_at

### Deployment

Represents an attempt to deploy an application.

Fields:

- id
- application_id
- environment_id
- release_id
- build_id
- status
- strategy
- trigger_type
- triggered_by
- rollback_of_deployment_id
- started_at
- completed_at
- error_message

### Release

Represents an immutable deployable version.

Fields:

- id
- application_id
- version
- images (one immutable digest per service; see release_images)
- compose_snapshot
- config_snapshot
- source_commit
- created_at

A release must reference immutable image digests, not mutable tags alone.

### Runtime Service

Represents an application component running on a VPS.

Examples:

- API
- Worker
- Web
- Redis
- PostgreSQL

Fields:

- id
- application_id
- environment_id
- server_id
- release_id
- service_name
- container_id
- status
- health_status

### Domain

Fields:

- id
- application_id
- environment_id
- service_name
- hostname
- internal_port
- challenge_type
- tls_enabled
- certificate_status

### Environment Variable

Fields:

- id
- environment_id
- key
- encrypted_value
- key_version
- is_secret
- kind (RUNTIME, BUILD_ARG, BUILD_SECRET)
- version
- updated_at

### Audit Event

Fields:

- id
- organization_id
- actor_id
- action
- resource_type
- resource_id
- metadata
- ip_address
- created_at

---

# 5. Database Schema

Use PostgreSQL with UUID primary keys.

All organization-owned records must have organization ownership enforced through application-level authorization: every query on organization-owned data is scoped by `organization_id`, directly or through its parent project. PostgreSQL Row-Level Security is not used in the MVP and may be evaluated later.

## 5.1. Identity & Organization

```sql
CREATE TABLE organizations (
    id UUID PRIMARY KEY,
    name VARCHAR(150) NOT NULL,
    slug VARCHAR(100) UNIQUE NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE users (
    id UUID PRIMARY KEY,
    email VARCHAR(255) UNIQUE NOT NULL,
    password_hash TEXT NOT NULL,
    display_name VARCHAR(150),
    status VARCHAR(30) NOT NULL DEFAULT 'ACTIVE',
    last_login_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE organization_members (
    organization_id UUID REFERENCES organizations(id),
    user_id UUID REFERENCES users(id),
    role VARCHAR(30) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (organization_id, user_id)
);

CREATE TABLE teams (
    id UUID PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES organizations(id),
    name VARCHAR(150) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE team_members (
    team_id UUID REFERENCES teams(id),
    user_id UUID REFERENCES users(id),
    PRIMARY KEY (team_id, user_id)
);

CREATE TABLE role_bindings (
    id UUID PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES organizations(id),
    subject_type VARCHAR(20) NOT NULL,   -- USER; TEAM in P1
    subject_id UUID NOT NULL,
    role VARCHAR(30) NOT NULL,
    resource_type VARCHAR(30) NOT NULL,  -- PROJECT in MVP; APPLICATION, ENVIRONMENT, SERVER in P1
    resource_id UUID NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (subject_type, subject_id, resource_type, resource_id)
);

CREATE TABLE user_sessions (
    id UUID PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users(id),
    token_hash TEXT NOT NULL UNIQUE,
    ip_address INET,
    user_agent TEXT,
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- P1
CREATE TABLE api_tokens (
    id UUID PRIMARY KEY,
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
```

`organization_members.role` holds the organization-wide role. `role_bindings` grants a role on an individual resource. The effective permission is the highest role from either source.

## 5.2. VPS & Agent

```sql
CREATE TABLE servers (
    id UUID PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES organizations(id),
    name VARCHAR(150) NOT NULL,
    hostname VARCHAR(255),
    ip_address VARCHAR(100),
    ssh_port INTEGER DEFAULT 22,
    connection_mode VARCHAR(20) NOT NULL,
    os_name VARCHAR(100),
    architecture VARCHAR(50),
    ssh_host_key_fingerprint TEXT,
    can_build BOOLEAN NOT NULL DEFAULT FALSE,
    status VARCHAR(30) NOT NULL DEFAULT 'PENDING',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE agents (
    id UUID PRIMARY KEY,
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
    id UUID PRIMARY KEY,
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
    id UUID PRIMARY KEY,
    server_id UUID NOT NULL REFERENCES servers(id),
    credential_type VARCHAR(30) NOT NULL,
    encrypted_payload BYTEA NOT NULL,
    key_version VARCHAR(50) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
```

Credential types:

- SSH_PRIVATE_KEY
- SSH_PASSWORD

Do not store plaintext credentials.

## 5.3. Projects & Applications

```sql
CREATE TABLE projects (
    id UUID PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES organizations(id),
    name VARCHAR(150) NOT NULL,
    slug VARCHAR(150) NOT NULL,
    description TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (organization_id, slug)
);

CREATE TABLE repositories (
    id UUID PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES organizations(id),
    provider VARCHAR(30) NOT NULL,
    repository_url TEXT NOT NULL,
    encrypted_access_token BYTEA,
    key_version VARCHAR(50),
    default_branch VARCHAR(150),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE registries (
    id UUID PRIMARY KEY,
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
    id UUID PRIMARY KEY,
    project_id UUID NOT NULL REFERENCES projects(id),
    repository_id UUID REFERENCES repositories(id),
    registry_id UUID REFERENCES registries(id),
    name VARCHAR(150) NOT NULL,
    slug VARCHAR(150) NOT NULL,
    source_type VARCHAR(30) NOT NULL,
    deployment_type VARCHAR(30) NOT NULL,
    dockerfile_path TEXT,
    compose_path TEXT,
    build_context TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (project_id, slug)
);

CREATE TABLE environments (
    id UUID PRIMARY KEY,
    application_id UUID NOT NULL REFERENCES applications(id),
    name VARCHAR(100) NOT NULL,
    slug VARCHAR(100) NOT NULL,
    deployment_branch VARCHAR(150),
    status VARCHAR(30) NOT NULL DEFAULT 'ACTIVE',
    default_strategy VARCHAR(30) NOT NULL DEFAULT 'RECREATE',
    pre_deploy_command TEXT,
    auto_rollback BOOLEAN NOT NULL DEFAULT TRUE,
    is_protected BOOLEAN NOT NULL DEFAULT FALSE,  -- enforced in P1
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (application_id, slug)
);

CREATE TABLE deployment_targets (
    id UUID PRIMARY KEY,
    environment_id UUID NOT NULL REFERENCES environments(id),
    server_id UUID NOT NULL REFERENCES servers(id),
    deployment_order INTEGER DEFAULT 0,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (environment_id, server_id)
);
```

## 5.4. Environment Variables

```sql
CREATE TABLE environment_variables (
    id UUID PRIMARY KEY,
    environment_id UUID NOT NULL REFERENCES environments(id),
    key VARCHAR(255) NOT NULL,
    encrypted_value BYTEA NOT NULL,
    key_version VARCHAR(50) NOT NULL,
    is_secret BOOLEAN NOT NULL DEFAULT TRUE,
    kind VARCHAR(20) NOT NULL DEFAULT 'RUNTIME',  -- RUNTIME, BUILD_ARG, BUILD_SECRET
    version INTEGER NOT NULL DEFAULT 1,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (environment_id, key)
);
```

Never expose encrypted secrets through ordinary list APIs.

## 5.5. Builds, Releases & Deployments

```sql
CREATE TABLE builds (
    id UUID PRIMARY KEY,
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

CREATE TABLE releases (
    id UUID PRIMARY KEY,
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
    id UUID PRIMARY KEY,
    application_id UUID NOT NULL REFERENCES applications(id),
    environment_id UUID NOT NULL REFERENCES environments(id),
    release_id UUID REFERENCES releases(id),
    build_id UUID REFERENCES builds(id),
    status VARCHAR(30) NOT NULL,
    strategy VARCHAR(30) NOT NULL DEFAULT 'RECREATE',
    trigger_type VARCHAR(30) NOT NULL,        -- MANUAL, GIT_WEBHOOK, ROLLBACK, API
    trigger_reference VARCHAR(255),           -- e.g. Git webhook delivery ID
    triggered_by UUID REFERENCES users(id),   -- NULL for webhook-triggered deployments
    rollback_of_deployment_id UUID REFERENCES deployments(id),
    error_message TEXT,
    started_at TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- At most one active deployment per environment (section 8.9).
-- ROLLING_BACK is excluded because automatic rollback runs as a separate, linked deployment.
CREATE UNIQUE INDEX uq_deployments_active_per_environment
ON deployments(environment_id)
WHERE status IN ('BUILDING', 'PUSHING_IMAGE', 'PREPARING_TARGETS',
                 'RUNNING_PRE_DEPLOY', 'DEPLOYING', 'HEALTH_CHECKING');

CREATE TABLE deployment_targets_execution (
    id UUID PRIMARY KEY,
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
```

Deployment logs should have retention policies. High-volume build output should eventually be stored in object storage rather than retained indefinitely in PostgreSQL.

## 5.6. Runtime & Domains

```sql
CREATE TABLE runtime_services (
    id UUID PRIMARY KEY,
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

CREATE TABLE domains (
    id UUID PRIMARY KEY,
    application_id UUID NOT NULL REFERENCES applications(id),
    environment_id UUID NOT NULL REFERENCES environments(id),
    hostname VARCHAR(255) NOT NULL UNIQUE,
    service_name VARCHAR(150) NOT NULL,
    internal_port INTEGER NOT NULL,
    challenge_type VARCHAR(20) NOT NULL DEFAULT 'HTTP01',  -- HTTP01, DNS01
    tls_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    certificate_status VARCHAR(30),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
```

## 5.7. Jobs & Audit

```sql
-- Background jobs use River's own tables, created by River's migrations (section 3.4).
-- Do not create a custom jobs table.

CREATE TABLE audit_events (
    id UUID PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES organizations(id),
    actor_id UUID REFERENCES users(id),
    action VARCHAR(100) NOT NULL,
    resource_type VARCHAR(100) NOT NULL,
    resource_id UUID,
    metadata JSONB,
    ip_address INET,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
```

Additional indexes:

- deployments(application_id, created_at DESC)
- builds(application_id, created_at DESC)
- deployment_logs(deployment_id, sequence_number)
- runtime_services(server_id, status)
- servers(organization_id, status)
- role_bindings(subject_type, subject_id)
- audit_events(organization_id, created_at DESC)

Use database migrations from the beginning.

---

# 6. API Specification

Base path:

`/api/v1`

All authenticated API requests use a session cookie or short-lived access token.

Use consistent response structures:

```json
{
  "data": {},
  "meta": {}
}
```

Errors:

```json
{
  "error": {
    "code": "DEPLOYMENT_FAILED",
    "message": "Deployment health check failed",
    "details": {}
  }
}
```

Use pagination for collection endpoints.

## 6.1. Authentication

| Method | Endpoint | Purpose |
|---|---|---|
| POST | /setup | Create the first administrator (only while no users exist) |
| POST | /auth/login | Login |
| POST | /auth/logout | Logout |
| POST | /auth/refresh | Refresh session |
| GET | /auth/me | Current user |
| POST | /auth/password/change | Change password |
| GET | /auth/sessions | List own sessions |
| DELETE | /auth/sessions/:id | Revoke a session |

## 6.2. Servers

| Method | Endpoint | Purpose |
|---|---|---|
| GET | /servers | List VPS |
| POST | /servers | Register VPS |
| GET | /servers/:id | VPS details |
| PATCH | /servers/:id | Update VPS |
| DELETE | /servers/:id | Remove VPS |
| POST | /servers/:id/test-connection | Test connectivity |
| POST | /servers/:id/install-agent | Generate one-time registration token and installation command |
| POST | /servers/:id/trust-host-key | Confirm SSH host key fingerprint (P1) |
| POST | /servers/:id/reconnect | Reconnect |
| GET | /servers/:id/metrics | Host metrics |
| GET | /servers/:id/runtime | Docker runtime info |

## 6.3. Agents

| Method | Endpoint | Purpose |
|---|---|---|
| GET | /agents | List agents |
| GET | /agents/:id | Agent details |
| POST | /agents/:id/revoke | Revoke agent |
| POST | /agents/:id/rotate-certificate | Rotate certificate |
| GET | /agents/:id/events | Agent events |

## 6.4. Projects & Applications

| Method | Endpoint | Purpose |
|---|---|---|
| GET | /projects | List projects |
| POST | /projects | Create project |
| GET | /projects/:id | Project details |
| PATCH | /projects/:id | Update project |
| DELETE | /projects/:id | Delete project |
| POST | /projects/:id/applications | Create application |
| GET | /applications/:id | Application details |
| PATCH | /applications/:id | Update application |
| DELETE | /applications/:id | Delete application |

## 6.5. Git Repositories

| Method | Endpoint | Purpose |
|---|---|---|
| POST | /repositories | Connect repository |
| GET | /repositories | List repositories |
| POST | /repositories/:id/test | Test access |
| POST | /repositories/:id/webhook | Configure webhook |
| POST | /webhooks/git/:provider | Receive Git webhook |

Webhook handlers must validate signatures, prevent replay, and enqueue work rather than building synchronously.

## 6.6. Environments

| Method | Endpoint | Purpose |
|---|---|---|
| GET | /applications/:id/environments | List environments |
| POST | /applications/:id/environments | Create environment |
| PATCH | /environments/:id | Update environment |
| DELETE | /environments/:id | Delete environment |
| GET | /environments/:id/variables | List variables |
| PUT | /environments/:id/variables | Upsert variables |
| DELETE | /environments/:id/variables/:key | Remove variable |
| POST | /environments/:id/targets | Add deployment target |
| DELETE | /environments/:id/targets/:targetId | Remove target |

Secret values must be masked in GET responses.

## 6.7. Builds

| Method | Endpoint | Purpose |
|---|---|---|
| POST | /applications/:id/builds | Start build |
| GET | /builds/:id | Build details |
| GET | /builds/:id/logs | Build logs |
| POST | /builds/:id/cancel | Cancel build |

## 6.8. Deployments

| Method | Endpoint | Purpose |
|---|---|---|
| POST | /environments/:id/deployments | Create deployment |
| GET | /deployments | List deployments |
| GET | /deployments/:id | Deployment details |
| GET | /deployments/:id/logs | Deployment logs |
| POST | /deployments/:id/cancel | Cancel deployment |
| POST | /deployments/:id/rollback | Rollback |
| POST | /deployments/:id/retry | Retry failed deployment |

Deployment creation request:

Build settings, deployment type, and targets come from the application and environment configuration. The request only selects what to deploy, and has the same shape for Dockerfile and Compose applications:

```json
{
  "source": {
    "branch": "main",
    "commit": "optional-commit-sha"
  },
  "release_id": null,
  "strategy": null
}
```

- `source` builds and deploys a new release from Git.
- `release_id` redeploys an existing release without building. It is mutually exclusive with `source`.
- `strategy` optionally overrides the environment's `default_strategy`, limited to strategies valid for the application type.

Validate configuration and permissions before creating jobs.

## 6.9. Runtime Operations

| Method | Endpoint | Purpose |
|---|---|---|
| GET | /applications/:id/services | List services |
| GET | /services/:id | Service details |
| GET | /services/:id/logs | Container logs |
| GET | /services/:id/stats | Container stats |
| POST | /services/:id/restart | Restart service |
| POST | /services/:id/stop | Stop service |
| POST | /services/:id/start | Start service |
| POST | /services/:id/redeploy | Redeploy |
| GET | /services/:id/events | Runtime events |

Container exec is not part of the MVP. When added (P1), it is disabled by default and enabled per environment by an Owner; it is a separately granted, audited permission and only ever opens a shell inside an application container, never on the host. Do not expose an unrestricted Docker API proxy.

## 6.10. Realtime API

WebSocket endpoint:

`/api/v1/ws`

Supported event types:

- deployment.status
- deployment.log
- build.status
- build.log
- server.status
- server.metrics
- agent.status
- container.status
- container.log

Clients must subscribe only to resources they are authorized to access.

- The handshake validates the `Origin` header and the session (protection against cross-site WebSocket hijacking).
- Subscriptions are re-authorized when permissions change.
- Connections are closed when their session is revoked.

## 6.11. Domains

| Method | Endpoint | Purpose |
|---|---|---|
| GET | /environments/:id/domains | List domains |
| POST | /environments/:id/domains | Add domain |
| DELETE | /domains/:id | Remove domain |
| POST | /domains/:id/verify | Check DNS and certificate status |

## 6.12. Registries

| Method | Endpoint | Purpose |
|---|---|---|
| GET | /registries | List registries |
| POST | /registries | Add registry |
| PATCH | /registries/:id | Update registry |
| DELETE | /registries/:id | Remove registry |
| POST | /registries/:id/test | Test credentials |

## 6.13. Members & Access

| Method | Endpoint | Purpose |
|---|---|---|
| GET | /members | List organization members |
| POST | /invitations | Invite user |
| PATCH | /members/:userId | Change organization role |
| DELETE | /members/:userId | Remove member |
| GET | /role-bindings | List resource-level role bindings |
| POST | /role-bindings | Grant a role on a resource |
| DELETE | /role-bindings/:id | Revoke a role binding |

## 6.14. Audit

| Method | Endpoint | Purpose |
|---|---|---|
| GET | /audit-events | Query audit events by actor, resource, action, and time range |

## 6.15. API Tokens (P1)

| Method | Endpoint | Purpose |
|---|---|---|
| GET | /api-tokens | List tokens |
| POST | /api-tokens | Create a scoped token (value shown once) |
| DELETE | /api-tokens/:id | Revoke token |

API tokens authenticate with `Authorization: Bearer <token>`. The minimal scope for CI is `deployments:create` on specific environments.

## 6.16. Agent Endpoints

Served on the dedicated Agent listener (section 7.1), not under `/api/v1`. The listener verifies client certificates when they are presented; every endpoint except `register` requires one.

| Method | Endpoint | Purpose |
|---|---|---|
| POST | /agent/v1/register | Exchange a one-time token and CSR for a certificate (no client certificate yet) |
| POST | /agent/v1/renew | Renew the certificate (mTLS) |
| GET | /agent/v1/connect | Persistent WebSocket connection (mTLS) |

Installation files are public, contain no secrets, and are served on the main HTTPS endpoint (section 15.3):

| Method | Endpoint | Purpose |
|---|---|---|
| GET | /agent/v1/install.sh | Install script |
| GET | /agent/v1/download/linux/:arch | Agent binary for `amd64` or `arm64` |
| GET | /agent/v1/download/linux/:arch.sig | Ed25519 signature of the binary, made by the release pipeline |

---

# 7. Agent Protocol

## 7.1. Communication Design

Agent communication uses outbound TLS connections.

Recommended MVP transport:

- HTTPS for registration and control requests.
- WebSocket over TLS for persistent communication.
- JSON messages with versioned schemas.
- mTLS for authenticated agent identity.
- A dedicated Agent listener (separate port or hostname). The Control Plane terminates mTLS on this listener itself; the reverse proxy routes it by SNI as TCP passthrough and never terminates it. This listener is the Agent Gateway: it validates client certificates, checks revocation, and rate-limits connection attempts and messages per Agent.

Control requests from the Control Plane to an Agent travel over that Agent's persistent WebSocket. The Agent never listens on a network port.

Do not build a custom transport protocol.

A later version can move to gRPC if there is a clear performance or streaming requirement.

## 7.2. Agent Registration

Registration flow:

```text
Administrator
    |
    v
Control Plane
    |
    | Generate short-lived registration token
    v
Installation Command
    |
    v
VPS Agent
    |
    | Register using one-time token + CSR
    v
Control Plane
    |
    | Verify token and server identity
    | Issue client certificate
    v
Agent receives certificate
    |
    v
Connect using mTLS
```

Registration token properties:

- Single-use.
- Short expiry.
- Scoped to one server.
- Revocable.
- Stored hashed in the database.

Never embed long-lived credentials in installation commands.

Agent PKI:

- An internal certificate authority is used only for Agents. Its private key lives only in the Certificate Signer (3.2), never in the API container or the database.
- The Agent generates its private key locally and sends a CSR. The private key never leaves the VPS.
- Each certificate identifies exactly one server: its subject is `urn:unified-server:server:<server-id>`, and the Agent Gateway maps every connection to that server ID.
- The CA private key is mounted only into the signer container (section 12.10).
- Agent certificates are valid for 30 days and are renewed automatically after two thirds of their lifetime.
- On every connection, the Control Plane checks the certificate serial against the `agents` table. A revoked Agent is rejected immediately, without relying on CRLs.
- During registration the Agent reports host facts (machine ID, hostname, OS, architecture), which are recorded and shown to the administrator.

## 7.3. Agent Message Envelope

Every message uses a versioned envelope:

```json
{
  "protocol_version": "1",
  "message_id": "uuid",
  "type": "operation.execute",
  "timestamp": "2026-01-01T00:00:00Z",
  "correlation_id": "uuid",
  "payload": {}
}
```

The protocol version must be negotiated during connection.

## 7.4. Agent Operations

Initial operation types:

| Operation | Purpose |
|---|---|
| server.info | Host information |
| server.metrics | Host metrics |
| docker.info | Docker runtime information |
| docker.list_containers | List containers |
| docker.container.logs | Stream logs |
| docker.container.restart | Restart container |
| docker.container.stop | Stop container |
| docker.container.start | Start container |
| build.execute | Build image |
| image.pull | Pull image |
| compose.validate | Validate Compose |
| compose.deploy | Deploy Compose |
| compose.remove | Remove Compose project |
| deployment.health_check | Verify deployment |
| service.deploy | Create and start containers for a release (Dockerfile applications) |
| service.retire | Stop and remove the containers of a previous release |
| container.run_one_off | Run a pre-deploy command in a one-off container |
| proxy.apply_routes | Write Traefik dynamic configuration for domains |
| policy.describe | Report the Agent's local deployment policy |

## 7.5. Operation Lifecycle

```text
RECEIVED
   |
   v
VALIDATING
   |
   v
ACCEPTED
   |
   v
RUNNING
   |
   +------> SUCCEEDED
   |
   +------> FAILED
   |
   +------> CANCELLED
```

Agent must report operation status to the Control Plane.

Every operation must contain:

- operation_id
- server_id
- deployment_id if applicable
- idempotency_key
- operation_type
- timeout
- payload
- created_at

## 7.6. Idempotency and Retry

The Control Plane must assume network messages can be duplicated.

Rules:

- Every operation has a unique ID.
- Agent persists recently completed operation IDs.
- Duplicate operations must not execute twice.
- Retry is allowed only for operations classified as retryable.
- Destructive operations require explicit authorization.
- Timeout must not automatically imply that an operation failed; reconcile actual runtime state.

## 7.7. Agent Reliability

Agent requirements:

- Automatic reconnect with exponential backoff and jitter.
- Heartbeat every 30 seconds.
- Mark offline after a configurable missed-heartbeat threshold.
- Resume event streaming after reconnect where possible.
- Local operation timeout.
- Bounded log buffers.
- Graceful shutdown.
- Version compatibility checks.
- Certificate rotation.

Agent should not store unrestricted long-lived Control Plane secrets.

## 7.8. Agentless Adapter Contract

Both Agent and SSH implementations must satisfy a common backend interface:

```go
type ServerExecutor interface {
    GetServerInfo(ctx context.Context) (*ServerInfo, error)

    GetRuntimeInfo(ctx context.Context) (*RuntimeInfo, error)

    Execute(ctx context.Context, op Operation) (*OperationResult, error)

    // GetOperation returns the actual state of an operation. It is used for
    // reconciliation after timeouts and reconnects (section 7.6).
    GetOperation(ctx context.Context, operationID string) (*OperationResult, error)

    Cancel(ctx context.Context, operationID string) error

    StreamLogs(ctx context.Context, req LogRequest) (<-chan LogEntry, error)

    Deploy(ctx context.Context, req DeployRequest) (*DeployResult, error)
}
```

Implementations:

- AgentExecutor (MVP)
- SSHExecutor (P1)

This keeps deployment orchestration independent of the connection mechanism.

---

# 8. Deployment Engine

This is the most important business domain in Unified Server.

## 8.1. Deployment Types

### Type A: Dockerfile Deployment

Developer connects a Git repository and provides:

- Branch.
- Dockerfile path.
- Build context.
- Build arguments.
- Image repository.
- Application port.
- Health check.
- Runtime configuration.

Workflow:

```text
Git Webhook
    |
    v
Create Build Job
    |
    v
Clone Source
    |
    v
Build Docker Image
    |
    v
Tag Image
    |
    v
Push to Registry
    |
    v
Create Immutable Release
    |
    v
Deploy to VPS Targets
    |
    v
Health Check
    |
    v
Mark Deployment Successful
```

### Type B: Docker Compose Deployment

Developer provides a Compose file.

Supported configuration:

- Services.
- Images.
- Build definitions (P1; in the MVP every Compose service must reference an image).
- Networks.
- Volumes.
- Ports.
- Environment variables.
- Health checks.
- Restart policies.
- Resource limits.

Workflow:

```text
Compose Source
    |
    v
Parse YAML
    |
    v
Validate Compose
    |
    v
Resolve Environment Variables
    |
    v
Validate Target Compatibility
    |
    v
Pull / Build Images
    |
    v
Deploy Compose Project
    |
    v
Verify Services
    |
    v
Create Release
```

MVP restrictions:

- No privileged containers by default.
- No host networking by default.
- No arbitrary host bind mounts without explicit approval.
- No Docker socket mount by default.
- No unrestricted external volume configuration.
- No automatic deletion of persistent volumes during redeployment.
- No `cap_add`, `pid: host`, `ipc: host`, or device mappings without explicit approval.
- Compose applications deploy to exactly one target (section 8.8).

Compose files must be parsed and validated before deployment. The policy is checked by the Control Plane before a job is created and again by the Agent before execution (section 12.6).

## 8.2. Build Strategy

The Build Engine must support an abstraction for build execution:

```go
type BuildExecutor interface {
    Build(ctx context.Context, req BuildRequest) (*BuildResult, error)
    Cancel(ctx context.Context, buildID string) error
}
```

Initial implementation:

- BuildKit on a VPS enabled as a builder (`servers.can_build`).
- Build image.
- Push image to the bundled registry or a configured external registry.
- Store immutable image digest.

Recommended design:

- Separate build execution from deployment execution.
- Allow different builder and runtime VPS.
- Do not assume the Control Plane itself is a safe or scalable build environment.
- Avoid sending raw environment secrets into Docker build arguments.
- Support build-time secrets using BuildKit secret mounts.

MVP builder rules:

- At least one server must be enabled as a builder. A dedicated builder VPS is recommended.
- Enabling builds on a server that runs Production workloads requires an explicit per-server opt-in, because building untrusted code on that host is equivalent to running it there. The dashboard shows a warning for such servers.
- BuildKit runs with CPU and memory limits so that a build cannot starve applications on the same host.
- Builders receive only short-lived, read-only, repository-scoped Git credentials (for example, GitHub App installation tokens). Long-lived Git credentials never leave the Control Plane.
- Production runtime secrets are never sent to builders.
- Builds never run on the Control Plane host.

## 8.3. Image Registry

Support:

- Docker Hub.
- GitHub Container Registry.
- Generic OCI-compatible registries.

The Control Plane installation includes an optional bundled OCI registry (CNCF Distribution). Agents reach it over the same outbound path they use for the Control Plane, so the first deployment does not need an external registry account.

Registry credentials must be encrypted at rest.

Agents receive registry pull credentials per operation and pass them to the Docker Engine API (`X-Registry-Auth`). Agents never write registry credentials to disk.

Image tags should include:

- Commit SHA.
- Release version.
- Optional human-readable tag.

Production deployment should use the image digest.

## 8.4. Deployment Strategies

Initial strategies:

### RECREATE

- Stop old service.
- Start new service.
- Verify health.
- Mark deployment successful.

Simple, but may cause downtime. Default for Compose applications.

### START_FIRST

Zero-downtime deployment on a single VPS. Default for Dockerfile applications that define a health check.

- Start the new container alongside the old one.
- Verify health.
- Switch Traefik routing to the new container.
- Drain and stop the old container.

If health verification fails, the old container keeps serving traffic and the deployment is marked failed. START_FIRST is not available for services that publish host ports or mount volumes that two containers cannot share safely.

### ROLLING

For multiple VPS targets. Each target is updated with START_FIRST when possible, otherwise RECREATE:

- Deploy to one target.
- Verify health.
- Continue to the next target.
- Stop on failure according to configured policy.

### BLUE_GREEN

Future feature, mainly for Compose applications.

- Start a new application version alongside the old version.
- Verify the new version.
- Switch proxy routing.
- Retain the old version for rollback.

Do not promise zero downtime for every Docker Compose configuration. It depends on the application's architecture, state handling, health checks, and reverse proxy.

## 8.5. Deployment State Machine

```text
PENDING
   |
   v
QUEUED
   |
   v
BUILDING
   |
   v
PUSHING_IMAGE
   |
   v
PREPARING_TARGETS
   |
   v
RUNNING_PRE_DEPLOY
   |
   v
DEPLOYING
   |
   v
HEALTH_CHECKING
   |
   +------> SUCCEEDED
   |
   +------> FAILED
   |
   +------> ROLLING_BACK
                  |
                  v
             ROLLED_BACK
```

Additional terminal states:

- CANCELLED
- PARTIALLY_SUCCEEDED
- TIMED_OUT

A multi-VPS deployment must track status independently for each target.

## 8.6. Failure Handling

Examples:

| Failure | Handling |
|---|---|
| Git clone failed | Fail build, preserve logs |
| Docker build failed | Fail build |
| Registry authentication failed | Fail push, notify |
| Agent offline | Retry with timeout |
| SSH connection failed | Retry based on policy |
| Compose validation failed | Reject before deployment |
| Image pull failed | Fail target |
| Pre-deploy command failed | Abort before switching traffic |
| Container startup failed | Capture logs |
| Health check failed | Mark target failed |
| Rolling deployment failed | Stop remaining rollout |
| Rollback failed | Mark rollback failure and alert |

A deployment must not be marked successful simply because Docker accepted the container creation request.

## 8.7. Rollback

Rollback creates a new deployment referencing a previous immutable release.

It must not mutate historical release records.

For Dockerfile deployments:

- Reuse previous image digest.
- Reapply the appropriate environment configuration.
- Redeploy.

For Compose deployments:

- Reuse previous Compose snapshot.
- Reuse previous image digests.
- Restore previous configuration snapshot.

Persistent volumes must not be automatically reverted or deleted.

## 8.8. Multi-VPS Rules (MVP)

- Multi-target deployments are allowed only for Dockerfile applications without named volumes or host bind mounts (stateless services).
- Compose applications deploy to exactly one target. Stateful services such as databases and queues therefore run on a single VPS.
- Each target runs a complete, independent copy of the application. There is no private networking between services on different VPS.
- Traffic across targets is distributed by DNS (multiple A/AAAA records) or an external load balancer (section 10).
- A multi-target deployment is SUCCEEDED only when every enabled target succeeds. Otherwise it ends as PARTIALLY_SUCCEEDED or FAILED according to the rollout policy.

## 8.9. Deployment Concurrency

- At most one deployment per environment can be active (from BUILDING through HEALTH_CHECKING). A partial unique index enforces this (section 5.5).
- A new deployment for an environment that already has an active deployment is queued.
- When a Git push triggers a deployment while an older webhook-triggered deployment for the same environment is still queued, the older one is cancelled as superseded. Running deployments are never cancelled automatically.
- Git webhooks are deduplicated by delivery ID (`deployments.trigger_reference`).

## 8.10. Pre-deploy Commands

- An environment may define a pre-deploy command, for example database migrations.
- It runs once per deployment, in a one-off container from the new release's image with the environment's runtime configuration, before any traffic switch.
- For multi-target deployments it runs on the first target only.
- A non-zero exit code or a timeout aborts the deployment before traffic is switched.
- Pre-deploy commands must be safe to run more than once. The platform does not roll back their effects.
- The command runs only inside a container of the application's own image, never on the host, and only as configured on the environment. There is no API to run an ad-hoc command.

## 8.11. Automatic Rollback

- Controlled per environment by `auto_rollback` (enabled by default).
- START_FIRST failures need no rollback, because the old container keeps serving traffic.
- In a ROLLING deployment, a failed target stops the rollout. If `auto_rollback` is enabled, targets that were already updated are redeployed with the previous release.
- The failed deployment moves to ROLLING_BACK and links to a new deployment with trigger type ROLLBACK (`rollback_of_deployment_id`). It becomes ROLLED_BACK when that deployment succeeds.
- If there is no previous successful release, the deployment fails without rollback.

---

# 9. Environment & Configuration Management

## 9.1. Environment Model

Each application can have multiple environments:

- Development.
- Staging.
- Production.

Each environment contains:

- Branch configuration.
- Deployment targets.
- Environment variables.
- Secrets.
- Domain configuration.
- Deployment policy.

## 9.2. Variable Types

Each variable has a kind and a secrecy flag:

| Kind | Used at | Notes |
|---|---|---|
| RUNTIME | Container runtime | Default |
| BUILD_ARG | Image build (`--build-arg`) | Must not be secret; visible in image history |
| BUILD_SECRET | Image build (BuildKit secret mount) | Never written into image layers |

`is_secret` controls masking and API visibility independently of kind. A secret variable cannot have kind BUILD_ARG.

Do not confuse build-time configuration with runtime configuration.

## 9.3. Secret Handling

Rules:

- Encrypt secret values before database persistence.
- Use envelope encryption.
- Keep the master encryption key outside PostgreSQL.
- Use a versioned encryption key.
- Never return secret plaintext through normal GET APIs.
- Mask secret values in logs.
- Avoid logging complete process environment.
- Never inject secrets into Docker build arguments; use BUILD_SECRET variables.
- Support secret rotation.

A production-ready installation should support external key management in a later release.

---

# 10. Domain & SSL Management

Use a reverse proxy on each target VPS that serves domains.

Recommended MVP option: Traefik, configured through its file provider.

Responsibilities:

- HTTP routing.
- HTTPS termination.
- ACME certificate issuance.
- Routing to application containers.
- Domain-to-service mapping.

Example:

```text
api.example.com
       |
       v
Traefik :443
       |
       v
Application Container :3000
```

Configuration rules:

- The Agent writes Traefik's dynamic configuration files. Traefik does not mount the Docker socket and does not read container labels.
- Each VPS has one shared proxy network. Only services with a domain join it; otherwise each application gets its own Docker network.
- Application containers do not publish host ports. Traefik reaches them over the proxy network.

Certificates:

- Single-target domains use the ACME HTTP-01 challenge.
- Domains served by multiple targets require the ACME DNS-01 challenge through a supported DNS provider (Cloudflare first). With HTTP-01, validation could reach a target that did not request the certificate.
- In the MVP each target obtains its own certificate. Central issuance is a later enhancement.

Traffic across multiple VPS:

- The MVP does not load-balance across VPS. Users point multiple DNS records at the targets or put an external load balancer in front of them.
- DNS round-robin is not health-aware. The documentation must state this limitation.

MVP requirements:

- Domain ownership validation where appropriate.
- DNS configuration instructions.
- HTTPS certificate issuance.
- Certificate renewal.
- Routing configuration.
- Domain removal.
- Deployment health validation.

Do not assume every VPS has public inbound connectivity. A VPS behind NAT can be managed and can run workers, but it cannot serve public domains without inbound ports 80/443 or an external tunnel. Document required ports and support custom reverse-proxy configuration later.

---

# 11. Monitoring & Operations

## 11.1. VPS Metrics

Collect:

- CPU usage.
- Memory usage.
- Disk usage.
- Network throughput.
- Uptime.
- Agent connectivity.
- Docker daemon health.

## 11.2. Application Metrics

Collect:

- Container status.
- Container CPU.
- Container memory.
- Container restart count.
- Container health status.
- Image version.
- Deployment version.

## 11.3. Logs

Support:

- Build logs.
- Deployment logs.
- Container stdout/stderr.
- Agent operation logs.
- Audit events.

Logs must be streamed through WebSocket to authorized users.

Apply retention limits and avoid storing secrets.

## 11.4. Health Checks

Support:

- Docker health check.
- HTTP health endpoint.
- TCP connection check.
- Startup timeout.
- Retry count.
- Grace period.

A deployment is successful only after its configured health criteria are met.

## 11.5. Collection and Retention

- Agents push host metrics every 15 seconds and container metrics every 30 seconds over their existing connection.
- MVP: the Control Plane keeps only the latest values and a short in-memory window for live charts. Raw metrics are not written to PostgreSQL.
- P1: 1-minute aggregates are stored in PostgreSQL for 30 days and power history charts and basic alerts.

---

# 12. Security Specification

Security is a core product requirement because the platform controls Docker on remote servers.

No architecture guarantees absolute security. The goal is to make each kind of compromise as hard as possible, to limit its blast radius, and to state the remaining risks plainly in the threat model and in the installation documentation.

Security priorities, in order. When requirements conflict, the higher priority wins:

1. **Organization isolation and RBAC:** no user can control another organization's servers (12.3).
2. **PKI and mTLS:** no one can impersonate an Agent (7.2, 12.4).
3. **Agent privilege isolation:** limit the damage when an Agent is compromised (12.4).
4. **Operation authorization:** the Control Plane never becomes an uncontrolled remote shell (7.4, 12.4, 12.6).
5. **Secrets encryption and audit:** protect credentials and trace every sensitive action (9.3, 12.8).
6. **Certificate rotation and signed updates:** keep long-running installations safe (7.2, 12.4).

Security layers, from the user down to the container runtime:

```text
Control Plane            Authentication · RBAC · Audit
      |
Operation Authorization  Allowlist · Payload validation · Idempotency · Approval policy   (12.11)
      |
Agent Gateway            mTLS · Certificate validation · Rate limits                        (7.1)
      |
VPS Agent                Operation allowlist · Validation · Local policy · Resource limits  (12.4)
      |
Docker Engine            Local Unix socket only · No public Docker TCP                      (12.6)
```

Non-negotiable principles. A design or code change that breaks one of them is rejected:

1. **No remote shell by default.** No API runs arbitrary shell commands on a host. Container exec (P1) is off by default and only opens a shell inside an application container (6.9).
2. **The CA is separated from the Control Plane.** The CA signing key is never in the API container or the database; only the Certificate Signer holds it (3.2, 12.10).
3. **Each Agent has its own identity.** Its certificate is bound to one server ID and supports revocation and renewal (7.2).
4. **Operations are governed by policy.** Permissions depend on the operation type, the environment, and the server (12.11).
5. **Agent binaries are signed.** Only binaries with a valid signature are installed, and updates can be rolled back (12.4, 15.3).

## 12.1. Threat Model

| Threat | Primary mitigations |
|---|---|
| Compromised Control Plane | Agent-side policy enforcement; Agent operation allowlist; no arbitrary command API; CA key held only by the separate Certificate Signer (3.2); cannot push unsigned Agent binaries (12.4) |
| Malicious Agent binary | Releases signed with an Ed25519 key held by the release pipeline, never by the Control Plane; the installer and installed Agents verify signatures against a pinned public key; the previous binary is kept for rollback |
| Compromised Agent (code execution in the Agent process) | Cannot be prevented, only contained: the Agent is root-equivalent on its own VPS through Docker. Per-server certificate; the Agent never receives other servers' secrets; revocation; non-root service user with systemd sandboxing; no listening port (12.4) |
| Expired Agent certificate | Automatic renewal at two thirds of the 30-day lifetime (MVP); otherwise re-registration with a new one-time token |
| Stolen SSH credentials (P1) | Envelope encryption; dedicated non-root deployment user; key rotation |
| Stolen Agent certificate | 30-day certificates; revocation checked on every connection; private key generated and kept on the VPS |
| Malicious Git repository or Dockerfile | Builds only on builder servers; build timeouts and resource limits; no production secrets during builds |
| Malicious Compose configuration | Policy validation by both Control Plane and Agent; explicit approval for dangerous options |
| Unauthorized container execution | Container exec is a separately granted, audited permission (P1) |
| Cross-organization data access | `organization_id` scoping in every query; per-resource authorization checks |
| Secret leakage through logs | Masking in logs; secrets never returned by list APIs; no full environment dumps |
| Compromised VPS | Agent identity scoped to one server; Agents never receive other servers' secrets; revocation |
| Replay or spoofed Agent messages | mTLS; message IDs and idempotency keys; timestamp validation |
| Cross-site WebSocket hijacking | `Origin` validation on the WebSocket handshake; authenticated sessions |

## 12.2. Authentication

- Secure password hashing using Argon2id.
- Secure session cookies.
- CSRF protection for cookie-based sessions.
- Rate limiting.
- Login attempt throttling.
- Session expiration.
- Session revocation.
- First administrator created through a one-time setup flow; no default credentials.
- Optional TOTP MFA.

OIDC can be added after the core authentication flow.

## 12.3. Authorization

Initial roles:

| Role | Permissions |
|---|---|
| Owner | Full organization control |
| Admin | Manage servers, projects, users |
| Developer | Manage assigned applications and deploy them (deploying to protected environments requires an explicit binding, P1) |
| Operator | Restart, stop, start, and view logs of applications; cannot change configuration or deploy |
| Viewer | Read-only access |

Authorization must support resource-level permissions:

- Organization.
- Project.
- Application.
- Environment.
- Server.
- Deployment.

Never rely on frontend visibility for access control.

Backend authorization is mandatory for every resource and operation.

MVP: organization roles plus project-level role bindings. P1: team bindings, environment- and server-level bindings, and protected environments.

## 12.4. Agent Security

- Unique identity per Agent.
- Mutual TLS.
- Certificate revocation.
- Certificate renewal (MVP): automatic at two thirds of the 30-day lifetime through `/agent/v1/renew`.
- One-time registration tokens.
- Strict message validation.
- Operation allowlist.
- Operation timeout.
- Rate limiting.
- Replay protection.
- Bounded output.
- Version validation.
- Local policy enforcement independent of the Control Plane.
- Private key generated on the VPS; certificates valid for 30 days.
- Signed binaries (MVP): Agent releases are signed with an Ed25519 key held by the release pipeline, never by the Control Plane. The installer verifies the signature before installing or upgrading and stops if verification fails.
- Self-update with rollback (P1): the Agent verifies the signature against the public key pinned at installation, keeps the previous binary, and rolls back automatically if the new version does not reconnect and pass its health check within 5 minutes.

The Agent must not expose an arbitrary command execution API or listen on any network port. Because it uses the Docker socket, the Agent is root-equivalent on its VPS.

### Agent privilege isolation

Two different threats must be kept apart:

- **Compromised Control Plane.** The Agent's operation allowlist and local policy reject everything outside the allowed operations and container options. A compromised Control Plane cannot run arbitrary commands or start privileged containers through the Agent.
- **Compromised Agent process**, for example through a remote code execution bug in the Agent. The Agent holds the Docker socket, so on its own VPS it is effectively root: it can start a privileged container itself. This cannot be prevented, only contained to that one VPS.

Containment measures (MVP):

- The Agent runs as a dedicated non-root system user (`unified-agent`) in the `docker` group. This does not limit what the Agent can do through Docker, but a bug outside the Docker code paths does not directly give root, and the Agent process cannot write to its root-owned binary or local policy file without going through Docker.
- The systemd unit applies sandboxing: `NoNewPrivileges=yes`, `ProtectSystem=strict`, `ProtectHome=yes`, `PrivateTmp=yes`, `ReadWritePaths=/var/lib/unified-agent`, `CapabilityBoundingSet=` (no capabilities), and `RestrictAddressFamilies=AF_UNIX AF_INET AF_INET6`.
- The state directory `/var/lib/unified-agent` (private key, certificates, Traefik dynamic configuration) has mode 0700; the private key file has mode 0600.
- Each Agent has its own certificate and never receives credentials or secrets of other servers.
- Revoking an Agent closes its live connection and rejects every later connection attempt.

Later: support rootless Docker, to reduce what a compromised Agent can reach.

## 12.5. SSH Security (P1)

- Validate SSH host keys (trust on first use with fingerprint confirmation; block on mismatch).
- Support dedicated deployment users.
- Encrypt private keys at rest.
- Never log credentials.
- Document that Docker access is root-equivalent; restricted sudo rules do not limit it.
- Avoid root login.
- Support key rotation.
- Apply SSH connection timeouts.

## 12.6. Docker Security

Important principle:

**Access to the Docker daemon is effectively privileged access to the host.**

Therefore:

- Never expose Docker TCP 2375 publicly.
- Restrict Docker socket access.
- Say it plainly: installing the Agent grants it root-equivalent control of the VPS through the Docker socket. The installation documentation states this, and the "Add server" screen shows the warning next to the install command.
- In Agent mode, the Agent is the only Unified Server component that accesses the local Docker socket (Traefik uses the file provider). SSH mode necessarily gives the deployment user Docker access.
- The Agent enforces a local policy file (root-owned, not modifiable by the Control Plane) that rejects privileged containers, host networking, host PID/IPC, Docker socket mounts, and host bind mounts outside an allowlist.
- Validate privileged mode.
- Validate host mounts.
- Restrict Docker socket mounts.
- Apply resource limits.
- Do not trust Compose files from untrusted repositories.
- Require elevated approval for dangerous configurations.

## 12.7. Build Security

Building an arbitrary repository is equivalent to executing untrusted code.

Requirements:

- Isolated build environment.
- Restricted network access where practical.
- Build timeouts.
- Resource limits.
- No access to production secrets during build.
- BuildKit secret mounts for authorized build secrets.
- Registry credentials scoped to required repositories.
- Image digest tracking.
- Optional vulnerability scanning in later releases.

## 12.8. Audit

Record:

- User login.
- Server registration.
- Agent installation and revocation.
- Credential changes.
- Environment variable changes.
- Deployment creation.
- Deployment cancellation.
- Rollback.
- Container operations.
- Permission changes.
- Domain changes.

Audit records are append-only: the application's database role has only INSERT and SELECT privileges on `audit_events`.

## 12.9. Web and API Security

- Validate the `Origin` header on WebSocket handshakes.
- Content Security Policy, secure and SameSite cookies, HSTS.
- Re-authorize active WebSocket subscriptions when permissions change; close connections when a session is revoked.
- API tokens (P1) are stored hashed, scoped, and expirable.

## 12.10. Key Management and Recovery

- The master encryption key is provided as a file mounted into the API and worker containers. The Agent CA private key is mounted only into the signer container; it is never in the API container or the database (external KMS or HSM in a later release).
- Losing the master key makes all stored secrets unrecoverable. Losing the CA key requires re-registering every Agent.
- The installation documentation must include a backup procedure covering PostgreSQL, the master key, and the CA key, stored separately from each other.
- Master key rotation re-wraps data keys without re-encrypting every payload (envelope encryption).

## 12.11. Operation Authorization

Every operation sent to an Agent passes through one authorization layer in the Control Plane before dispatch, whether a user, an API token, a Git webhook, or an automation triggered it. Nothing reaches an Agent without it.

Checks, in order:

1. **Allowlist:** the operation type exists in the protocol (7.4). There is no generic command operation.
2. **Policy:** the principal may perform this operation type on this environment and server (see the policy model below).
3. **Payload validation:** the payload matches the versioned schema of its operation type, and container options pass the deployment policy (8.1, 12.6).
4. **Idempotency:** the operation carries a unique ID and an idempotency key (7.6).
5. **Approval policy:** operations that require approval wait for it (P2).

The Agent repeats checks 1 and 3 on its own before executing (12.4, 12.6).

Policy model: a decision is a function of (principal, operation type, environment, server). Each operation type maps to a permission action, for example `deployment.create` or `service.restart`.

| Release | Policy dimensions enforced |
|---|---|
| MVP | Operation type × organization role and project role binding |
| P1 | Environment- and server-level bindings; protected environments, where only explicitly bound roles may deploy |
| P2 | Approval rules per operation type and environment, for example a second person for Production deployments |

Non-human triggers are checked too: a Git webhook can only deploy to environments that enable auto-deploy and is recorded with trigger type `GIT_WEBHOOK`; API tokens are limited to their scopes (P1).

---

# 13. Frontend Information Architecture

## 13.1. Main Navigation

```text
Unified Server
|
+-- Overview
|
+-- Projects
|    |
|    +-- Project Detail
|         |
|         +-- Applications
|         +-- Environments
|         +-- Deployments
|         +-- Domains
|         +-- Settings
|
+-- Servers
|    |
|    +-- Server Inventory
|    +-- Server Detail
|         |
|         +-- Overview
|         +-- Applications
|         +-- Containers
|         +-- Metrics
|         +-- Agent
|
+-- Deployments
|
+-- Registries
|
+-- Integrations
|
+-- Team & Access
|    |
|    +-- Members
|    +-- Role Bindings
|    +-- Audit Log
|
+-- Settings
```

## 13.2. Dashboard

Show:

- Total VPS.
- Online VPS.
- Offline VPS.
- Total applications.
- Running containers.
- Failed deployments.
- Recent deployments.
- Recent infrastructure events.

## 13.3. Application Detail

Tabs:

- Overview.
- Deployments.
- Runtime.
- Logs.
- Domains.
- Environment.
- Settings.

## 13.4. Deployment Detail

Show:

- Deployment status.
- Git commit.
- Image digest.
- Build logs.
- Target VPS list.
- Per-target execution status.
- Health check result.
- Error details.
- Rollback action.

## 13.5. Server Detail

Show:

- Hostname and IP.
- Connection mode.
- Agent status.
- CPU / RAM / Disk.
- Docker version.
- Running containers.
- Applications hosted on this server.
- Recent operations.

---

# 14. Repository Structure

Use a monorepo.

```text
unified-server/
|
+-- apps/
|   |
|   +-- web/
|   |   +-- src/
|   |       +-- app/
|   |       +-- components/
|   |       +-- features/
|   |       |   +-- auth/
|   |       |   +-- projects/
|   |       |   +-- applications/
|   |       |   +-- deployments/
|   |       |   +-- servers/
|   |       |   +-- environments/
|   |       |   +-- monitoring/
|   |       +-- hooks/
|   |       +-- lib/
|   |
|   +-- api/
|       +-- cmd/
|       |   +-- server/
|       |   +-- worker/
|       |   +-- signer/
|       +-- internal/
|           +-- auth/
|           +-- organization/
|           +-- iam/
|           +-- server/
|           +-- agent/
|           +-- ssh/
|           +-- project/
|           +-- application/
|           +-- repository/
|           +-- build/
|           +-- deployment/
|           +-- release/
|           +-- environment/
|           +-- encryption/
|           +-- pki/
|           +-- registry/
|           +-- runtime/
|           +-- domain/
|           +-- monitoring/
|           +-- audit/
|           +-- jobs/
|           +-- platform/      (config, database, HTTP server)
|           +-- store/         (sqlc-generated queries)
|
+-- agent/
|   +-- cmd/
|   |   +-- agent/
|   +-- internal/
|       +-- registration/
|       +-- transport/
|       +-- docker/
|       +-- build/
|       +-- compose/
|       +-- metrics/
|       +-- operations/
|       +-- policy/
|       +-- proxy/
|       +-- security/
|
+-- packages/
|   +-- protocol/      (Go, shared by API and Agent)
|   +-- api-client/    (TypeScript, generated from OpenAPI)
|
+-- migrations/
|
+-- deployments/
|   +-- docker-compose/
|   +-- traefik/
|   +-- agent/         (install.sh, unified-agent.service)
|   +-- examples/
|
+-- docs/
|   +-- architecture/
|   +-- api/
|   +-- agent-protocol/
|   +-- security/
|   +-- deployment/
|
+-- docker-compose.yml
+-- Dockerfile
+-- Makefile
+-- README.md
```

Keep modules inside one Go application initially.

Use a single Go module at the repository root (covering `apps/api`, `agent`, and `packages/protocol`) and pnpm workspaces for TypeScript packages.

Separate API and worker processes can use the same compiled codebase and database.

---

# 15. Deployment Architecture

## 15.1. Control Plane Installation

The platform itself should be installable with Docker Compose.

Initial services:

```text
Control Plane VPS
|
+-- unified-web
|
+-- unified-api
|
+-- unified-worker
|
+-- unified-signer (holds the Agent CA key)
|
+-- PostgreSQL
|
+-- Traefik (TLS passthrough for the Agent endpoint)
|
+-- unified-registry (optional bundled OCI registry)
|
+-- Optional object storage
```

The API and worker may be separate processes but should share the same codebase and domain modules.

Do not require users to install Redis or a message broker for the initial deployment.

The master encryption key is mounted into `unified-api` and `unified-worker`, and the Agent CA key only into `unified-signer`, as files from the host. Neither is stored in the database or written into the Compose file (section 12.10).

## 15.2. Managed VPS Installation

Agent mode:

```text
Managed VPS
|
+-- unified-agent (systemd service, non-root user in the docker group)
|
+-- Docker Engine
|
+-- Docker Compose Plugin
|
+-- Traefik (required on servers that serve domains)
|
+-- Application Containers
```

Agentless mode (P1):

```text
Managed VPS
|
+-- SSH
|
+-- Docker Engine
|
+-- Docker Compose Plugin
|
+-- Application Containers
```

## 15.3. Agent Installation (Native Binary + systemd)

The Agent is a single static Go binary installed directly on the VPS and supervised by systemd. It is not distributed as a container image:

- The Agent manages Docker itself. Inside a container it would stop whenever the Docker daemon restarts or is upgraded, and it could not report that Docker is down.
- systemd provides restart on failure, the sandboxing required by section 12.4, and logs in journald.
- A static binary has no runtime dependencies on the VPS.

Requirements: Linux with systemd (Ubuntu 22.04/24.04, Debian 12; RHEL-compatible 9 best effort), amd64 or arm64, Docker Engine 24+ with the Compose plugin. Distributions without systemd (for example Alpine with OpenRC) are not supported in the MVP.

### File layout

| Path | Owner and mode | Content |
|---|---|---|
| `/usr/local/bin/unified-agent` | root:root 0755 | Agent binary |
| `/etc/unified-agent/agent.yaml` | root:unified-agent 0640 | Control Plane URL and CA certificate fingerprint |
| `/etc/unified-agent/policy.yaml` | root:root 0644 | Local deployment policy (12.6); the Agent can read but not modify it |
| `/var/lib/unified-agent/` | unified-agent 0700 | Private key (0600), certificate, CA certificate, recent operation IDs, Traefik dynamic configuration |
| `/etc/systemd/system/unified-agent.service` | root:root 0644 | systemd unit |

### Installation flow

1. An administrator clicks "Add server". The dashboard shows the install command, with a one-time registration token valid for 1 hour, and the Docker privilege warning (12.6).
2. The administrator runs the command on the VPS:

   ```sh
   curl -fsSL https://<control-plane>/agent/v1/install.sh | sudo UNIFIED_TOKEN=<token> sh
   ```

   The token is single-use and expires, so it is harmless once the installation has finished, even though it remains in the shell history.
3. The install script:
   - checks systemd, the architecture, and the Docker Engine version;
   - creates the system user `unified-agent` (no login shell, no home directory) and adds it to the `docker` group;
   - downloads the binary and its signature for the architecture from the Control Plane, and verifies the Ed25519 signature against the release public key embedded in the script; the installation stops if verification fails;
   - writes `agent.yaml`, `policy.yaml`, and the systemd unit;
   - runs `unified-agent register` as `unified-agent`: the Agent generates its private key and CSR locally and exchanges them, with the token, for a certificate;
   - enables and starts the service.
4. The Agent connects to the Control Plane and the server becomes ONLINE.

The VPS only needs outbound HTTPS to the Control Plane, which serves both the install script and the binaries. The binaries always match the Control Plane's version.

The Control Plane only distributes binaries; it cannot sign them. Because the install script is itself served by the Control Plane, the documentation publishes the release public key fingerprint so that administrators can check the script before running it. Installed Agents pin the key, so later upgrades stay verifiable even if the Control Plane is compromised.

### systemd unit

```ini
[Unit]
Description=Unified Server Agent
After=network-online.target docker.service
Wants=network-online.target

[Service]
User=unified-agent
Group=unified-agent
SupplementaryGroups=docker
ExecStart=/usr/local/bin/unified-agent run --config /etc/unified-agent/agent.yaml
Restart=always
RestartSec=5
StateDirectory=unified-agent
StateDirectoryMode=0700
NoNewPrivileges=yes
ProtectSystem=strict
ProtectHome=yes
PrivateTmp=yes
ReadWritePaths=/var/lib/unified-agent
CapabilityBoundingSet=
RestrictAddressFamilies=AF_UNIX AF_INET AF_INET6

[Install]
WantedBy=multi-user.target
```

The unit uses `After=docker.service` without `Requires=`: when Docker stops, the Agent keeps running and reports that the Docker daemon is unavailable.

### Operations

- **Logs:** `journalctl -u unified-agent`.
- **Upgrade:** MVP: run the install script again with `--upgrade`; it verifies the signature, keeps the Agent's identity, keeps the previous binary, replaces the binary, and restarts the service. `--rollback` restores the previous binary. P1: signed self-update with automatic rollback (12.4).
- **Uninstall:** the install script with `--uninstall` stops the service and removes the unit, binary, configuration, state, and user. Uninstalling does not revoke the Agent; the administrator also revokes it in the dashboard.

### Local development

Docker Desktop cannot easily run systemd. For day-to-day development, run `unified-agent run` in the foreground in a Linux container on the Compose network, with the Docker socket mounted. Test the real install script and systemd unit on a Linux VM (for example Multipass or Lima) before each release.

---

# 16. MVP Roadmap

Phases are vertical slices: each phase ends with a working, demonstrable workflow. Phases 0–3 form the MVP and deliver every P0 module (section 2.1). Phase 4 completes the first production release (P1).

## Phase 0 — Foundation and Security Baseline

Deliverables:

- Monorepo, Go backend, React frontend.
- PostgreSQL with migrations; River job queue.
- One-time setup flow for the first administrator.
- Authentication: Argon2id, sessions, CSRF protection, login throttling.
- Default organization; organization roles and project-level role bindings.
- Envelope encryption service with the master key outside PostgreSQL.
- Append-only audit log.
- Docker Compose installation.
- Basic CI pipeline.

Acceptance:

- User can install the Control Plane and create the first administrator without default credentials.
- User can login and create a project.
- Stored secrets are encrypted; plaintext never appears in the database or in logs.
- Login and project creation appear in the audit log.

## Phase 1 — First Deployment (vertical slice of section 20)

Deliverables:

- Server inventory (create, list, update, delete servers).
- Agent registration (one-time token, CSR, internal CA in the separate signer process), mTLS Agent Gateway, heartbeat, automatic certificate renewal, revocation.
- Operation authorization layer (12.11): allowlist, policy by operation type and role, payload validation, idempotency.
- Agent operation allowlist enforced from the first Agent release: unknown operation types are rejected.
- Agent-side policy enforcement.
- Agent installed natively as a non-root systemd service with sandboxing, through the install script and a signed binary that is verified before installation (12.4, 15.3); the install screen shows the Docker privilege warning (12.6).
- Audit events for server registration and for Agent installation, registration, and revocation (12.8).
- Docker runtime detection.
- GitHub repository integration.
- Dockerfile application and environment configuration, including secrets.
- Build on a builder VPS with BuildKit; push to the bundled registry.
- Deployment job, Agent operation protocol, deployment state machine, deployment logs.
- Traefik on the target VPS (file provider); custom domain with an HTTP-01 certificate.
- Health checks.

Acceptance:

- A Node.js application from a GitHub repository is online at a custom domain with HTTPS on one Agent-managed VPS.
- The VPS opens no inbound port other than 80/443 for the application; the Agent opens none.
- Build and deployment logs stream live.
- A failing health check marks the deployment FAILED.
- The Agent rejects an operation type that is not on its allowlist.
- Agent certificates renew automatically before they expire (verified with a short test lifetime).
- A revoked Agent cannot reconnect.
- The installer refuses a binary whose signature does not verify.
- The API container has no access to the CA private key.

## Phase 2 — Multi-VPS, Compose, and Zero-downtime

Deliverables:

- Multiple deployment targets; ROLLING strategy for Dockerfile applications.
- START_FIRST strategy (zero-downtime on a single VPS).
- Compose applications on a single target, with policy validation.
- Per-target execution status and PARTIALLY_SUCCEEDED handling.
- Per-environment deployment lock; superseding of queued webhook deployments.
- Git webhook auto-deploy.
- DNS-01 certificates for multi-target domains.
- Pre-deploy commands.

Acceptance:

- Three VPS are registered using the Agent, including one behind NAT with no inbound ports open.
- A Dockerfile application rolls out to two VPS; a failing second target stops the rollout.
- A single-VPS application is redeployed without dropped requests.
- A multi-service Compose application is deployed to one VPS.
- A Compose file with `privileged: true` or a Docker socket mount is rejected by the Control Plane, and also by the Agent when the Control Plane check is bypassed in a test.

## Phase 3 — Operations and Releases

Deliverables:

- Container listing, logs, and live metrics.
- Restart / stop / start / redeploy.
- Release history and rollback; automatic rollback policy.
- Live host metrics.
- WebSocket events with authorization and `Origin` checks.

Acceptance:

- Developer can operate an application without using SSH.
- Developer can inspect runtime logs and live metrics.
- Developer can roll back to a previous release; the rollback is recorded as a new deployment.
- A Viewer cannot deploy, restart, or read secret values.

## Phase 4 — First Production Release (P1)

Deliverables:

- Teams; environment- and server-level permissions; protected environments.
- API tokens for CI.
- Agentless SSH mode.
- Container exec (privileged, audited).
- Metrics history and basic alerts.
- Notifications.
- Agent self-update with signature verification and automatic rollback.
- Control Plane backup and restore procedure (database, master key, CA key).
- Security hardening and documentation.

Acceptance:

- A CI pipeline deploys using a scoped API token.
- Only authorized roles can deploy to a protected Production environment.
- A server without the Agent can be deployed to over SSH.
- The Control Plane can be restored on a new host from documented backups, and existing Agents reconnect without re-registration.

---

# 17. MVP Definition of Done

A release qualifies as MVP when Phases 0–3 are complete and the following workflow works end-to-end:

1. Install Unified Server using Docker Compose.
2. Create the first administrator through the setup flow (no default credentials).
3. Register three VPS servers using the Agent, at least one of them behind NAT with no inbound ports open.
4. Connect a GitHub repository.
5. Create an application using Dockerfile.
6. Create an application using Docker Compose.
7. Configure Development and Production environments.
8. Configure secrets and environment variables; secret values are masked in the UI and API.
9. Build an image and push it to the bundled registry; the release records the image digest.
10. Deploy the Dockerfile application to two VPS with the ROLLING strategy.
11. Deploy the Compose application to one VPS.
12. Serve an application on a custom domain with HTTPS.
13. Redeploy an application with START_FIRST without downtime.
14. Stream build and deployment logs.
15. View application status, container status, and basic VPS metrics.
16. Restart and redeploy applications.
17. Roll back to a previous immutable release.
18. Validate application health after deployment; a failed health check never results in SUCCEEDED.
19. Reject a Compose file that requests privileged mode or mounts the Docker socket.
20. Ensure unauthorized users cannot perform restricted operations.
21. Ensure the Docker API is not exposed and the Agent opens no listening port.
22. Show deployments, secret changes, and server registrations in the audit log.

---

# 18. Engineering Principles

## 18.1. Architecture

- Modular monolith first.
- Separate domain logic from transport and persistence.
- Agent and SSH adapters implement the same execution interface.
- Deployment engine must not depend on a specific connection mechanism.
- Use interfaces at integration boundaries, not everywhere.
- Keep database transactions short.
- Use asynchronous jobs for long-running operations.

## 18.2. Reliability

- Idempotent jobs.
- Explicit state machines.
- Bounded retries.
- Operation timeouts.
- Deployment reconciliation.
- Agent reconnect.
- Graceful shutdown.
- Structured logs.
- Correlation IDs.

## 18.3. Data Integrity

- Immutable releases.
- Image digest tracking.
- Versioned configuration snapshots.
- Audit records.
- Database migrations.
- Explicit cleanup policies.

## 18.4. Performance

- Pagination for resource lists.
- WebSocket for realtime events.
- Batch metric ingestion.
- Log retention.
- Avoid high-frequency PostgreSQL writes for raw metrics.
- Use aggregation for historical metric views.

## 18.5. Extensibility

Future extension points:

- Additional Git providers.
- Additional OCI registries.
- Additional reverse proxies.
- Additional build executors.
- Additional deployment strategies.
- Additional server runtimes.
- Optional Kubernetes integration in a future major version.

---

# 19. Product Differentiation

Unified Server should not attempt to replicate every feature in Termix, Portainer, Coolify, Dokploy, or Komodo.

"One Control Plane for deploying applications across multiple VPS" is not a differentiator on its own: Coolify and Dokploy already offer it, managing servers over SSH.

## 19.1. Differentiators

1. **Outbound-only Agent.** Servers behind NAT or strict firewalls can be managed without opening SSH or any other inbound port to the Control Plane. Agents authenticate with short-lived mTLS certificates.
2. **Verifiable releases across independent VPS.** Every release is immutable and pinned by image digest. Rollouts track each target separately and roll across independent VPS without Docker Swarm.
3. **Enforceable deployment policy.** Dangerous container options are rejected by both the Control Plane and the Agent, so a compromised Control Plane cannot silently deploy privileged containers.
4. **Small footprint.** The complete Control Plane runs on 1 vCPU / 1 GB RAM (section 2.2).
5. **Access control and audit in the open-source edition.** RBAC, resource-level permissions, and audit logs are not reserved for a paid tier.

The MVP must demonstrate differentiators 1–3 (section 17).

## 19.2. Competitive Landscape (as of November 2026)

| Product | Overlap | Difference from Unified Server |
|---|---|---|
| Coolify | Self-hosted PaaS, multi-server, Git deployments, rollbacks | Manages servers over SSH; documented minimum of 2 CPU / 2 GB RAM |
| Dokploy | Self-hosted PaaS, remote servers, build servers, Traefik | Manages remote servers over SSH; custom roles and audit logs are Enterprise features |
| Komodo | Build and deploy across many servers | Uses its own agent (Periphery). Verify its connection direction before claiming differentiator 1 against it |
| Kamal | Multi-server Docker deployments with a zero-downtime proxy | CLI only, SSH-based, no dashboard |
| Termix | Server management, SSH, Docker over SSH | Server operations tool, not an application deployment platform |
| Portainer | Docker and Compose management | Centered on container management rather than building and releasing applications from source |

## 19.3. Product Priorities

1. Excellent multi-VPS deployment experience.
2. Reliable Dockerfile and Compose deployments.
3. Simple environment and secret management.
4. Clear release history and rollback.
5. Consistent application operations.
6. Secure outbound Agent connectivity, with agentless SSH as a fallback.
7. Small infrastructure footprint.

The product should optimize for developers who want the convenience of a PaaS while retaining control of their own VPS infrastructure.

---

# 20. Initial Product Milestone

The first demonstrable product should support:

```text
Developer
   |
   v
Unified Server Dashboard
   |
   v
Connect GitHub Repository
   |
   v
Select Dockerfile / Compose
   |
   v
Configure Environment
   |
   v
Select VPS
   |
   v
Deploy
   |
   v
Build Image
   |
   v
Push Registry
   |
   v
Run Container
   |
   v
Health Check
   |
   v
Route Domain (HTTPS)
   |
   v
Application Online
```

The first goal is not to build a complete DevOps platform.

The first goal is to make this workflow reliable, secure, observable, and easy to use.

**Unified Server: Deploy and operate applications across your VPS infrastructure — without managing SSH and Docker manually.**

---

# Appendix A. Revision Notes

## v3.2 (2026-11-25)

- Section 12: added the security layers diagram and five non-negotiable principles.
- Principle 2 (CA separated from the Control Plane): new Certificate Signer process (3.2); the CA key is mounted only into `unified-signer`, never into the API container or the database (7.2, 12.10, 15.1). Previously the CA key was mounted into the Control Plane container.
- Principle 5 (signed Agent binaries): Ed25519 signatures from the release pipeline are verified by the installer in the MVP, replacing the SHA-256 checksum served by the Control Plane; `--rollback` in the MVP, automatic rollback with self-update in P1 (12.4, 15.3, 6.16).
- Principle 4 (operations governed by policy): new section 12.11, Operation Authorization, with ordered checks and a policy model by operation type, environment, and server across MVP, P1, and P2.
- Principle 1 (no remote shell): container exec is off by default and container-only; pre-deploy commands run only inside the application's image (6.9, 8.10).
- Principle 3: Agent certificates are bound to the server ID (`urn:unified-server:server:<id>`) (7.2).
- Agent Gateway named and given rate limits (7.1). Threat model: compromised Control Plane updated; malicious Agent binary added.

## v3.1 (2026-11-25)

- Section 12: added the ordered security priorities and the statement that no architecture is absolutely secure.
- Threat model: added a compromised Agent process and expired Agent certificates.
- Section 12.4: added Agent privilege isolation (compromised Control Plane vs. compromised Agent; non-root service user, systemd sandboxing, state directory permissions).
- Section 12.6: the Docker privilege warning is required in the installation documentation and on the "Add server" screen.
- Certificate renewal and revocation are MVP. Phase 1 now also covers server inventory, the operation allowlist from the first Agent release, the sandboxed installation, and Agent audit events.
- Repository structure (section 14): `encryption/` replaces `secrets/`; added `platform/`, `store/`, and `deployments/agent/`.
- Agent installation model: native binary supervised by systemd, with file layout, install flow, unit file, upgrade, uninstall, and local development (section 15.3). Install script and binaries are served by the Control Plane (section 6.16).

## v3 (2026-11-25)

- MVP connectivity is Agent-only. Agentless SSH mode moved to P1 and is documented as lower assurance.
- Priorities, roadmap, and Definition of Done aligned: P0 = Phases 0–3 = MVP. The security baseline moved to Phase 0; Domain & SSL and Release Management moved to P0.
- Roadmap reorganized into vertical slices that follow section 20.
- Added multi-VPS rules, deployment concurrency, the START_FIRST zero-downtime strategy, pre-deploy commands, and automatic rollback (sections 8.4 and 8.8–8.11).
- Build rules: builder servers, short-lived Git credentials, bundled registry, per-operation pull credentials. Compose `build:` deferred to P1.
- Domain & SSL: Traefik file provider (no Docker socket), proxy network convention, HTTP-01 vs DNS-01, no cross-VPS load balancing in the MVP.
- Agent PKI, dedicated Agent listener with TLS passthrough, Agent-side policy enforcement, threat-to-mitigation table, key management and recovery.
- Schema: added release_images, role_bindings, user_sessions, api_tokens, agent_registration_tokens, and registries; new columns for host keys, builders, variable kinds, and trigger types; River replaces the custom jobs table; unique index for active deployments.
- API: setup, sessions, domains, registries, members and role bindings, audit events, API tokens, and Agent endpoints; one deployment request shape.
- Added non-functional targets (section 2.2) and rewrote product differentiation (section 19).