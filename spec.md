# Unified Server — Đặc tả kỹ thuật

**Sản phẩm:** Unified Server  
**Loại:** Nền tảng tự host để triển khai ứng dụng lên nhiều VPS  
**Giấy phép:** Apache-2.0 (đề xuất)  
**Trạng thái:** Thiết kế kỹ thuật / Đặc tả MVP  
**Phiên bản:** v3.2 — 2026-11-25 (xem Phụ lục A)  
**Kiến trúc:** Modular Monolith + VPS Agent kết nối outbound (chế độ SSH không cần agent ở P1)  
**Mô hình triển khai:** Dockerfile + Docker Compose  
**Phạm vi hạ tầng:** Nhiều VPS độc lập

---

# 1. Tổng quan sản phẩm

## 1.1. Tầm nhìn

Unified Server là nền tảng mã nguồn mở, tự host, giúp developer triển khai và vận hành ứng dụng trên nhiều VPS mà không phải tự quản lý kết nối SSH, lệnh Docker, script deploy hay cấu hình hạ tầng.

Nền tảng cung cấp một control plane tập trung để:

- Kết nối và quản lý nhiều VPS.
- Kết nối Git repository.
- Build Docker image từ mã nguồn.
- Deploy ứng dụng bằng Dockerfile hoặc Docker Compose.
- Quản lý environment và secret của ứng dụng.
- Quản lý domain, reverse proxy và chứng chỉ SSL.
- Giám sát ứng dụng, container và tài nguyên VPS.
- Theo dõi lịch sử deployment và hỗ trợ rollback.
- Quản lý người dùng, team, phân quyền và phê duyệt deployment.

## 1.2. Nguyên tắc sản phẩm

1. Developer là trên hết: deploy ứng dụng là luồng công việc chính.
2. Docker-native: runtime ban đầu là Docker Engine và Docker Compose.
3. Multi-VPS: một Control Plane quản lý nhiều VPS độc lập.
4. Ưu tiên kết nối qua Agent: VPS Agent chỉ kết nối outbound là chế độ chính; SSH không cần agent là phương án dự phòng với khả năng hạn chế (P1).
5. Tự host: toàn bộ nền tảng chạy được bằng Docker Compose.
6. Mặc định an toàn: không public Docker TCP API.
7. Kiến trúc đơn giản: modular monolith, không phải microservices.
8. Mở rộng được: cho phép thêm deployment provider và runtime trong tương lai.
9. Phòng thủ nhiều lớp: chính sách deployment được thực thi ở cả Control Plane lẫn Agent.
10. Workload sống lâu hơn Control Plane: ứng dụng đang chạy vẫn phục vụ traffic khi Control Plane hoặc Agent không khả dụng.

## 1.3. Người dùng mục tiêu

- Developer cá nhân deploy ứng dụng lên VPS.
- Team phát triển nhỏ.
- Freelancer quản lý môi trường của nhiều khách hàng.
- Công ty nhỏ chạy ứng dụng production trên VPS.
- Người đam mê self-hosting.

Persona chính của MVP: một team nhỏ (1–10 developer) deploy web app stateless và worker lên 2–20 VPS, trong đó một số nằm sau NAT hoặc firewall chặt.

## 1.4. Ngoài phạm vi MVP

- Điều phối Kubernetes.
- Docker Swarm.
- Provision toàn bộ hạ tầng cloud.
- Public Docker API tùy ý.
- Thay thế SSH bastion đa năng.
- Trình dựng pipeline CI/CD đầy đủ.
- Cơ sở dữ liệu phân tán.
- High availability đa region cho Control Plane.
- Service mesh nâng cao và điều phối mạng container.
- Cân bằng tải có nhận biết health giữa các VPS (dùng bản ghi DNS hoặc load balancer bên ngoài).
- Mạng private giữa các service chạy trên các VPS khác nhau.
- Mục `build:` trong Compose (ở MVP, ứng dụng Compose phải tham chiếu image có sẵn).
- Chạy build trên host của Control Plane.

---

# 2. Phạm vi sản phẩm

## 2.1. Các module chính

| Module | Trách nhiệm | Ưu tiên |
|---|---|---|
| Identity & Access | Người dùng, vai trò trong organization, phân quyền theo project | P0 |
| Security Baseline | Mã hóa credential và secret, audit log, PKI cho Agent với certificate signer riêng, binary Agent có chữ ký, phân quyền operation | P0 |
| VPS Inventory | Đăng ký và quản lý server | P0 |
| Agent Management | Đăng ký Agent, kết nối mTLS, heartbeat, gia hạn chứng chỉ, thu hồi | P0 |
| Project Management | Project và ứng dụng | P0 |
| Git Integration | Tích hợp repository và webhook GitHub | P0 |
| Build Engine | Build Docker image trên builder server | P0 |
| Image Registry | OCI registry đi kèm và registry bên ngoài | P0 |
| Deployment Engine | Deploy bằng Dockerfile và Compose | P0 |
| Environment Management | Biến môi trường và secret | P0 |
| Domain & SSL | Định tuyến domain và chứng chỉ | P0 |
| Release Management | Lịch sử release và rollback | P0 |
| Application Operations | Log, restart, stop, redeploy | P0 |
| Monitoring (live) | Metric hiện tại của host và container | P0 |
| Teams & Fine-grained Access | Team, phân quyền theo environment và server, environment được bảo vệ | P1 |
| API Tokens | Token có phạm vi cho CI và tự động hóa | P1 |
| Agentless SSH Mode | Phương án dự phòng không cần Agent, khả năng hạn chế | P1 |
| Container Exec | Truy cập tương tác vào container, có đặc quyền và được audit | P1 |
| Metrics History & Alerts | Metric tổng hợp và cảnh báo cơ bản | P1 |
| Notifications | Email, Discord, Slack, Telegram | P1 |
| Control Plane Backup & Recovery | Sao lưu và khôi phục database, master key và CA key | P1 |
| Agent Self-update | Tự cập nhật có chữ ký với rollback tự động | P1 |
| Automation | Job định kỳ và webhook | P2 |
| Application Data Backup | Sao lưu và khôi phục persistent volume | P2 |
| Approval Workflow | Phê duyệt deployment production | P2 |

P0 = bắt buộc cho MVP (Phase 0–3, mục 16; Definition of Done, mục 17).  
P1 = bắt buộc cho bản production đầu tiên (Phase 4).  
P2 = cải tiến về sau.

Bảng này là nguồn duy nhất xác định phạm vi. Roadmap và Definition of Done không được mâu thuẫn với nó.

## 2.2. Yêu cầu phi chức năng (mục tiêu MVP)

| Lĩnh vực | Mục tiêu |
|---|---|
| Quy mô | Tối đa 50 VPS, 100 ứng dụng, 3 build đồng thời và 50 người dùng dashboard đồng thời trên mỗi bản cài đặt |
| Tài nguyên Control Plane | API + worker + web ≤ 256 MB RAM khi rảnh; toàn bộ stack (gồm PostgreSQL, Traefik và registry đi kèm) chạy được trên 1 vCPU / 1 GB RAM |
| Tài nguyên Agent | ≤ 30 MB RSS và < 1% CPU khi rảnh |
| Nền tảng Agent | Linux amd64 và arm64 có systemd; hỗ trợ Ubuntu 22.04/24.04 và Debian 12; RHEL-compatible 9 ở mức cố gắng; không hỗ trợ OpenRC/Alpine trong MVP |
| Runtime | Docker Engine 24+ với plugin Docker Compose v2 |
| Tính sẵn sàng | Một instance Control Plane duy nhất; ứng dụng đang chạy vẫn phục vụ traffic khi Control Plane hoặc Agent ngừng hoạt động |
| Thời gian lưu mặc định | Log deployment 30 ngày; audit event 1 năm; metric chỉ live trong MVP (tổng hợp theo phút trong 30 ngày ở P1) |
| Trình duyệt | Hai phiên bản mới nhất của Chrome, Firefox, Safari và Edge |

---

# 3. Kiến trúc hệ thống

## 3.1. Kiến trúc tổng thể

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

Mũi tên thể hiện hướng điều khiển. Agent tự mở kết nối (outbound từ VPS); Control Plane không bao giờ kết nối vào VPS có Agent.

## 3.2. Các thành phần kiến trúc

### Control Plane

Trách nhiệm:

- Xác thực và phân quyền.
- Inventory VPS và Agent.
- Quản lý project và ứng dụng.
- Tích hợp Git repository.
- Điều phối build và deployment.
- Quản lý environment và secret.
- Quản lý trạng thái deployment.
- Phân phối event qua WebSocket.
- Ghi audit log.
- Lập lịch job và quản lý retry.
- Agent Gateway: listener mTLS riêng dành cho Agent (7.1).
- Phân quyền operation: mọi operation gửi tới Agent đều phải qua các bước kiểm tra ở mục 12.11.

Control Plane không được thực thi trực tiếp lệnh Docker tùy ý từ request của trình duyệt.

### Certificate Signer

Một tiến trình nhỏ, tách riêng (`unified-signer`, build từ cùng codebase), giữ private key của Agent CA. API và database không bao giờ có key này.

- API chỉ yêu cầu signer ký CSR sau khi đã xác thực registration token hoặc chứng chỉ hiện tại của Agent.
- Signer chỉ cấp chứng chỉ leaf dùng cho xác thực client (30 ngày, subject gắn với server ID). Signer không thể cấp chứng chỉ CA hay chứng chỉ server.
- Signer giới hạn tốc độ cấp và ghi log mọi chứng chỉ đã ký.
- API kết nối tới signer qua kênh cục bộ không lộ ra ngoài host Control Plane (một Unix socket trên volume dùng chung).

Vì vậy, nếu API bị chiếm quyền, kẻ tấn công chỉ có thể xin chứng chỉ cho các server đã tồn tại, với tốc độ giới hạn và có log cho từng lần, chứ không thể lấy cắp CA key.

### VPS Agent

Một binary Go tĩnh duy nhất (linux/amd64, linux/arm64), cài trực tiếp trên mỗi VPS được quản lý và được systemd giám sát (mục 15.3).

Trách nhiệm:

- Đăng ký với Control Plane.
- Duy trì kết nối outbound an toàn.
- Báo cáo metric và tình trạng của host.
- Giao tiếp với Docker Engine qua Unix socket cục bộ.
- Thực thi các operation deployment đã được phân quyền.
- Stream log container và event runtime.
- Build Dockerfile bằng BuildKit trên các server được bật vai trò builder.
- Thực thi deployment Compose.
- Thực thi chính sách deployment cục bộ, độc lập với Control Plane.
- Quản lý cấu hình động của Traefik qua file provider.
- Pull image bằng credential registry cấp riêng cho từng operation mà không ghi xuống đĩa.
- Báo cáo trạng thái và lỗi của operation.

### Agentless SSH Adapter (P1)

Cung cấp phương thức kết nối dự phòng cho server không có Agent. Không thuộc MVP.

Trách nhiệm:

- Thiết lập kết nối SSH và xác thực host key (tin tưởng ở lần đầu, kèm administrator xác nhận fingerprint; chặn khi không khớp).
- Truy cập Docker Engine API bằng cách chạy `docker system dial-stdio` trên một phiên SSH, để dùng chung code path Engine API với chế độ Agent.
- Chạy `docker compose` qua SSH cho deployment Compose; đồng bộ file Compose và cấu hình sinh ra tới `/opt/unified-server/apps/` qua SFTP.
- Lấy thông tin cơ bản của server.
- Lấy log và trạng thái container bằng polling.

Chế độ agentless có khả năng hạn chế hơn và mức bảo đảm an ninh thấp hơn chế độ Agent:

- User deployment phải dùng được Docker daemon, tức là tương đương root. Quy tắc sudo hạn chế không làm giảm điều này.
- Không có thực thi chính sách cục bộ; chính sách chỉ được Control Plane thực thi.
- VPS phải chấp nhận SSH inbound từ Control Plane.
- Telemetry realtime và stream event bị hạn chế.

Adapter không bao giờ được để lộ credential SSH không giới hạn hay một endpoint thực thi lệnh chung chung cho client frontend.

## 3.3. Các mô hình kết nối

### Chế độ Agent

Chế độ được ưu tiên.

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

Yêu cầu mạng:

- VPS mở được kết nối outbound tới Control Plane.
- Không cần port Agent public inbound.
- Agent dùng chứng chỉ và danh tính riêng.
- Agent chỉ chấp nhận operation đã được phân quyền.
- Agent kết nối tới endpoint dành riêng cho Agent (mục 7.1), nơi Control Plane tự terminate mTLS; reverse proxy phía trước Control Plane chuyển tiếp nguyên traffic TLS này mà không terminate.
- Agent không mở port lắng nghe nào trên VPS.

### Chế độ Agentless (P1)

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

Yêu cầu:

- Port SSH truy cập được từ Control Plane.
- User deployment riêng (không phải root) thuộc nhóm `docker`. User này tương đương root; xem mục 3.2.
- Xác thực SSH host key.
- Không có port Docker TCP public.

Chế độ agentless hỗ trợ deployment và vận hành cơ bản, nhưng telemetry realtime và stream event bị hạn chế.

## 3.4. Technology stack đề xuất

| Lớp | Công nghệ |
|---|---|
| Frontend | React + TypeScript + Vite |
| UI Components | Tailwind CSS + shadcn/ui |
| Data Fetching | TanStack Query |
| Routing | React Router |
| Forms | React Hook Form + Zod |
| Backend | Go |
| HTTP Framework | Echo (handler trả về error, giúp error envelope nhất quán) |
| Database | PostgreSQL |
| Database Access | sqlc + pgx (SQL tường minh, khớp với mục 5) |
| Migrations | golang-migrate |
| Background Jobs | River (job queue dựa trên PostgreSQL) |
| Agent | Go |
| Runtime | Docker Engine API |
| Build | Docker BuildKit |
| Compose | Docker Compose V2 |
| Realtime | WebSocket |
| SSH (P1) | golang.org/x/crypto/ssh |
| Reverse Proxy | Traefik (file provider) |
| TLS | ACME |
| Image Registry | CNCF Distribution (đi kèm, tùy chọn) |
| Deployment | Docker Compose |

Không đưa Kafka, NATS, Redis hay Kubernetes vào MVP ban đầu.

Dùng River cho job, retry và lập lịch dựa trên PostgreSQL thay vì tự viết queue.

---

# 4. Mô hình miền (Domain Model)

## 4.1. Quan hệ giữa các thực thể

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

## 4.2. Các thực thể chính

### Organization

Đại diện cho một workspace.

Các trường:

- id
- name
- slug
- created_at
- updated_at

MVP có thể chỉ hỗ trợ một organization mặc định nhưng vẫn giữ quyền sở hữu theo organization trong mô hình dữ liệu.

### User

Đại diện cho một người dùng đã xác thực.

Các trường:

- id
- email
- password_hash
- display_name
- status
- last_login_at
- created_at

### Team

Đại diện cho một nhóm người dùng.

Các trường:

- id
- organization_id
- name
- description

### VPS

Đại diện cho một server hạ tầng.

Các trường:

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

Các chế độ kết nối:

- AGENT
- SSH (P1)

### Agent

Đại diện cho phần mềm chạy trên một VPS.

Các trường:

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

Đại diện cho một nhóm ứng dụng theo logic.

Các trường:

- id
- organization_id
- name
- slug
- description

### Application

Đại diện cho một ứng dụng có thể deploy.

Các trường:

- id
- project_id
- name
- slug
- source_type
- deployment_type
- repository_id
- created_at

Các loại nguồn (source type):

- GIT
- IMAGE
- COMPOSE_FILE

Các loại deployment:

- DOCKERFILE
- DOCKER_COMPOSE

### Environment

Đại diện cho một môi trường của ứng dụng.

Ví dụ:

- Development
- Staging
- Production

Các trường:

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

Xác định nơi ứng dụng chạy.

Các trường:

- id
- environment_id
- server_id
- deployment_order
- enabled

Một deployment có thể nhắm tới một hoặc nhiều VPS (giới hạn của MVP ở mục 8.8).

### Build

Đại diện cho một lần build Docker image.

Các trường:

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

Đại diện cho một lần thử deploy ứng dụng.

Các trường:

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

Đại diện cho một phiên bản bất biến (immutable) có thể deploy.

Các trường:

- id
- application_id
- version
- images (mỗi service một digest bất biến; xem release_images)
- compose_snapshot
- config_snapshot
- source_commit
- created_at

Release phải tham chiếu image digest bất biến, không chỉ dùng tag có thể thay đổi.

### Runtime Service

Đại diện cho một thành phần của ứng dụng đang chạy trên VPS.

Ví dụ:

- API
- Worker
- Web
- Redis
- PostgreSQL

Các trường:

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

Các trường:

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

Các trường:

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

Các trường:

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

# 5. Lược đồ cơ sở dữ liệu

Dùng PostgreSQL với khóa chính UUID.

Mọi bản ghi thuộc về organization phải được bảo đảm quyền sở hữu bằng phân quyền ở tầng ứng dụng: mọi truy vấn trên dữ liệu thuộc organization đều được giới hạn theo `organization_id`, trực tiếp hoặc thông qua project cha. MVP không dùng Row-Level Security của PostgreSQL; có thể cân nhắc sau.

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

`organization_members.role` lưu vai trò trên toàn organization. `role_bindings` cấp vai trò trên từng resource riêng lẻ. Quyền thực tế là vai trò cao nhất từ hai nguồn này.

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

Các loại credential:

- SSH_PRIVATE_KEY
- SSH_PASSWORD

Không lưu credential ở dạng plaintext.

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

Không bao giờ trả secret đã mã hóa qua các API liệt kê thông thường.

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

Log deployment nên có chính sách thời gian lưu. Output build khối lượng lớn về lâu dài nên lưu ở object storage thay vì giữ vô thời hạn trong PostgreSQL.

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

Các index bổ sung:

- deployments(application_id, created_at DESC)
- builds(application_id, created_at DESC)
- deployment_logs(deployment_id, sequence_number)
- runtime_services(server_id, status)
- servers(organization_id, status)
- role_bindings(subject_type, subject_id)
- audit_events(organization_id, created_at DESC)

Dùng database migration ngay từ đầu.

---

# 6. Đặc tả API

Base path:

`/api/v1`

Mọi request API đã xác thực dùng session cookie hoặc access token ngắn hạn.

Dùng cấu trúc response nhất quán:

```json
{
  "data": {},
  "meta": {}
}
```

Lỗi:

```json
{
  "error": {
    "code": "DEPLOYMENT_FAILED",
    "message": "Deployment health check failed",
    "details": {}
  }
}
```

Dùng phân trang cho các endpoint trả về danh sách.

## 6.1. Xác thực

| Method | Endpoint | Mục đích |
|---|---|---|
| POST | /setup | Tạo administrator đầu tiên (chỉ khi chưa có user nào) |
| POST | /auth/login | Đăng nhập |
| POST | /auth/logout | Đăng xuất |
| POST | /auth/refresh | Làm mới session |
| GET | /auth/me | User hiện tại |
| POST | /auth/password/change | Đổi mật khẩu |
| GET | /auth/sessions | Liệt kê session của chính mình |
| DELETE | /auth/sessions/:id | Thu hồi một session |

## 6.2. Servers

| Method | Endpoint | Mục đích |
|---|---|---|
| GET | /servers | Liệt kê VPS |
| POST | /servers | Đăng ký VPS |
| GET | /servers/:id | Chi tiết VPS |
| PATCH | /servers/:id | Cập nhật VPS |
| DELETE | /servers/:id | Xóa VPS |
| POST | /servers/:id/test-connection | Kiểm tra kết nối |
| POST | /servers/:id/install-agent | Tạo registration token dùng một lần và lệnh cài đặt |
| POST | /servers/:id/trust-host-key | Xác nhận fingerprint SSH host key (P1) |
| POST | /servers/:id/reconnect | Kết nối lại |
| GET | /servers/:id/metrics | Metric của host |
| GET | /servers/:id/runtime | Thông tin Docker runtime |

## 6.3. Agents

| Method | Endpoint | Mục đích |
|---|---|---|
| GET | /agents | Liệt kê agent |
| GET | /agents/:id | Chi tiết agent |
| POST | /agents/:id/revoke | Thu hồi agent |
| POST | /agents/:id/rotate-certificate | Xoay vòng chứng chỉ |
| GET | /agents/:id/events | Event của agent |

## 6.4. Projects & Applications

| Method | Endpoint | Mục đích |
|---|---|---|
| GET | /projects | Liệt kê project |
| POST | /projects | Tạo project |
| GET | /projects/:id | Chi tiết project |
| PATCH | /projects/:id | Cập nhật project |
| DELETE | /projects/:id | Xóa project |
| POST | /projects/:id/applications | Tạo ứng dụng |
| GET | /applications/:id | Chi tiết ứng dụng |
| PATCH | /applications/:id | Cập nhật ứng dụng |
| DELETE | /applications/:id | Xóa ứng dụng |

## 6.5. Git Repositories

| Method | Endpoint | Mục đích |
|---|---|---|
| POST | /repositories | Kết nối repository |
| GET | /repositories | Liệt kê repository |
| POST | /repositories/:id/test | Kiểm tra quyền truy cập |
| POST | /repositories/:id/webhook | Cấu hình webhook |
| POST | /webhooks/git/:provider | Nhận Git webhook |

Handler webhook phải xác thực chữ ký, chống replay và đưa công việc vào queue thay vì build đồng bộ.

## 6.6. Environments

| Method | Endpoint | Mục đích |
|---|---|---|
| GET | /applications/:id/environments | Liệt kê environment |
| POST | /applications/:id/environments | Tạo environment |
| PATCH | /environments/:id | Cập nhật environment |
| DELETE | /environments/:id | Xóa environment |
| GET | /environments/:id/variables | Liệt kê biến |
| PUT | /environments/:id/variables | Upsert biến |
| DELETE | /environments/:id/variables/:key | Xóa biến |
| POST | /environments/:id/targets | Thêm deployment target |
| DELETE | /environments/:id/targets/:targetId | Xóa target |

Giá trị secret phải được che (mask) trong response GET.

## 6.7. Builds

| Method | Endpoint | Mục đích |
|---|---|---|
| POST | /applications/:id/builds | Bắt đầu build |
| GET | /builds/:id | Chi tiết build |
| GET | /builds/:id/logs | Log build |
| POST | /builds/:id/cancel | Hủy build |

## 6.8. Deployments

| Method | Endpoint | Mục đích |
|---|---|---|
| POST | /environments/:id/deployments | Tạo deployment |
| GET | /deployments | Liệt kê deployment |
| GET | /deployments/:id | Chi tiết deployment |
| GET | /deployments/:id/logs | Log deployment |
| POST | /deployments/:id/cancel | Hủy deployment |
| POST | /deployments/:id/rollback | Rollback |
| POST | /deployments/:id/retry | Thử lại deployment thất bại |

Request tạo deployment:

Cấu hình build, loại deployment và target lấy từ cấu hình của application và environment. Request chỉ chọn cái cần deploy, và có cùng dạng cho cả ứng dụng Dockerfile lẫn Compose:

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

- `source` build và deploy một release mới từ Git.
- `release_id` deploy lại một release có sẵn mà không build. Không dùng đồng thời với `source`.
- `strategy` tùy chọn ghi đè `default_strategy` của environment, chỉ trong các strategy hợp lệ với loại ứng dụng.

Kiểm tra cấu hình và quyền trước khi tạo job.

## 6.9. Thao tác runtime

| Method | Endpoint | Mục đích |
|---|---|---|
| GET | /applications/:id/services | Liệt kê service |
| GET | /services/:id | Chi tiết service |
| GET | /services/:id/logs | Log container |
| GET | /services/:id/stats | Thống kê container |
| POST | /services/:id/restart | Restart service |
| POST | /services/:id/stop | Dừng service |
| POST | /services/:id/start | Khởi động service |
| POST | /services/:id/redeploy | Deploy lại |
| GET | /services/:id/events | Event runtime |

Container exec không thuộc MVP. Khi được thêm (P1), tính năng này mặc định tắt và do Owner bật cho từng environment; đây là quyền được cấp riêng, có audit, và chỉ mở shell bên trong container ứng dụng, không bao giờ trên host. Không public một proxy Docker API không giới hạn.

## 6.10. Realtime API

Endpoint WebSocket:

`/api/v1/ws`

Các loại event được hỗ trợ:

- deployment.status
- deployment.log
- build.status
- build.log
- server.status
- server.metrics
- agent.status
- container.status
- container.log

Client chỉ được subscribe các resource mà họ có quyền truy cập.

- Handshake kiểm tra header `Origin` và session (chống cross-site WebSocket hijacking).
- Subscription được phân quyền lại khi quyền thay đổi.
- Kết nối bị đóng khi session của nó bị thu hồi.

## 6.11. Domains

| Method | Endpoint | Mục đích |
|---|---|---|
| GET | /environments/:id/domains | Liệt kê domain |
| POST | /environments/:id/domains | Thêm domain |
| DELETE | /domains/:id | Xóa domain |
| POST | /domains/:id/verify | Kiểm tra DNS và trạng thái chứng chỉ |

## 6.12. Registries

| Method | Endpoint | Mục đích |
|---|---|---|
| GET | /registries | Liệt kê registry |
| POST | /registries | Thêm registry |
| PATCH | /registries/:id | Cập nhật registry |
| DELETE | /registries/:id | Xóa registry |
| POST | /registries/:id/test | Kiểm tra credential |

## 6.13. Thành viên & quyền truy cập

| Method | Endpoint | Mục đích |
|---|---|---|
| GET | /members | Liệt kê thành viên organization |
| POST | /invitations | Mời user |
| PATCH | /members/:userId | Đổi vai trò trong organization |
| DELETE | /members/:userId | Xóa thành viên |
| GET | /role-bindings | Liệt kê role binding theo resource |
| POST | /role-bindings | Cấp vai trò trên một resource |
| DELETE | /role-bindings/:id | Thu hồi role binding |

## 6.14. Audit

| Method | Endpoint | Mục đích |
|---|---|---|
| GET | /audit-events | Truy vấn audit event theo người thực hiện, resource, action và khoảng thời gian |

## 6.15. API Tokens (P1)

| Method | Endpoint | Mục đích |
|---|---|---|
| GET | /api-tokens | Liệt kê token |
| POST | /api-tokens | Tạo token có phạm vi (giá trị chỉ hiển thị một lần) |
| DELETE | /api-tokens/:id | Thu hồi token |

API token xác thực bằng `Authorization: Bearer <token>`. Phạm vi tối thiểu cho CI là `deployments:create` trên các environment cụ thể.

## 6.16. Endpoint dành cho Agent

Phục vụ trên listener Agent riêng (mục 7.1), không nằm dưới `/api/v1`. Listener xác minh chứng chỉ client khi được gửi lên; mọi endpoint trừ `register` đều bắt buộc có chứng chỉ.

| Method | Endpoint | Mục đích |
|---|---|---|
| POST | /agent/v1/register | Đổi token dùng một lần và CSR lấy chứng chỉ (chưa có chứng chỉ client) |
| POST | /agent/v1/renew | Gia hạn chứng chỉ (mTLS) |
| GET | /agent/v1/connect | Kết nối WebSocket lâu dài (mTLS) |

File cài đặt là public, không chứa secret và được phục vụ trên endpoint HTTPS chính (mục 15.3):

| Method | Endpoint | Mục đích |
|---|---|---|
| GET | /agent/v1/install.sh | Script cài đặt |
| GET | /agent/v1/download/linux/:arch | Binary Agent cho `amd64` hoặc `arm64` |
| GET | /agent/v1/download/linux/:arch.sig | Chữ ký Ed25519 của binary, do release pipeline tạo |

---

# 7. Agent Protocol

## 7.1. Thiết kế giao tiếp

Agent giao tiếp bằng kết nối TLS outbound.

Transport đề xuất cho MVP:

- HTTPS cho đăng ký và các request điều khiển.
- WebSocket qua TLS cho kết nối lâu dài.
- Message JSON với schema có phiên bản.
- mTLS để xác thực danh tính agent.
- Một listener riêng cho Agent (port hoặc hostname riêng). Control Plane tự terminate mTLS trên listener này; reverse proxy định tuyến theo SNI ở dạng TCP passthrough và không bao giờ terminate. Listener này là Agent Gateway: nó xác thực chứng chỉ client, kiểm tra thu hồi, và giới hạn tốc độ kết nối cũng như message theo từng Agent.

Request điều khiển từ Control Plane tới Agent đi qua WebSocket lâu dài của chính Agent đó. Agent không bao giờ lắng nghe trên port mạng.

Không tự xây dựng giao thức transport riêng.

Phiên bản sau có thể chuyển sang gRPC nếu có yêu cầu rõ ràng về hiệu năng hoặc streaming.

## 7.2. Đăng ký Agent

Luồng đăng ký:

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

Thuộc tính của registration token:

- Dùng một lần.
- Hết hạn nhanh.
- Giới hạn cho một server.
- Thu hồi được.
- Lưu dạng hash trong database.

Không bao giờ nhúng credential dài hạn vào lệnh cài đặt.

PKI của Agent:

- Một certificate authority nội bộ chỉ dùng cho Agent. Private key của CA chỉ nằm trong Certificate Signer (3.2), không bao giờ ở container API hay trong database.
- Agent tự tạo private key tại chỗ và gửi CSR. Private key không bao giờ rời khỏi VPS.
- Mỗi chứng chỉ định danh đúng một server: subject là `urn:unified-server:server:<server-id>`, và Agent Gateway ánh xạ mọi kết nối tới server ID đó.
- Private key của CA chỉ được mount vào container signer (mục 12.10).
- Chứng chỉ Agent có hiệu lực 30 ngày và được tự động gia hạn sau 2/3 thời gian hiệu lực.
- Ở mỗi kết nối, Control Plane đối chiếu serial của chứng chỉ với bảng `agents`. Agent đã bị thu hồi bị từ chối ngay, không phụ thuộc CRL.
- Khi đăng ký, Agent báo cáo thông tin host (machine ID, hostname, OS, kiến trúc); thông tin này được lưu lại và hiển thị cho administrator.

## 7.3. Envelope của message Agent

Mọi message đều dùng envelope có phiên bản:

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

Phiên bản protocol phải được thương lượng khi kết nối.

## 7.4. Các operation của Agent

Các loại operation ban đầu:

| Operation | Mục đích |
|---|---|
| server.info | Thông tin host |
| server.metrics | Metric của host |
| docker.info | Thông tin Docker runtime |
| docker.list_containers | Liệt kê container |
| docker.container.logs | Stream log |
| docker.container.restart | Restart container |
| docker.container.stop | Dừng container |
| docker.container.start | Khởi động container |
| build.execute | Build image |
| image.pull | Pull image |
| compose.validate | Kiểm tra Compose |
| compose.deploy | Deploy Compose |
| compose.remove | Xóa Compose project |
| deployment.health_check | Xác minh deployment |
| service.deploy | Tạo và khởi động container cho một release (ứng dụng Dockerfile) |
| service.retire | Dừng và xóa container của release trước |
| container.run_one_off | Chạy lệnh pre-deploy trong một container dùng một lần |
| proxy.apply_routes | Ghi cấu hình động Traefik cho domain |
| policy.describe | Báo cáo chính sách deployment cục bộ của Agent |

## 7.5. Vòng đời operation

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

Agent phải báo cáo trạng thái operation về Control Plane.

Mỗi operation phải chứa:

- operation_id
- server_id
- deployment_id nếu có
- idempotency_key
- operation_type
- timeout
- payload
- created_at

## 7.6. Idempotency và retry

Control Plane phải giả định message mạng có thể bị trùng lặp.

Quy tắc:

- Mỗi operation có ID duy nhất.
- Agent lưu lại ID của các operation đã hoàn thành gần đây.
- Operation trùng lặp không được thực thi hai lần.
- Chỉ được retry các operation được phân loại là retryable.
- Operation phá hủy (destructive) cần được phân quyền tường minh.
- Timeout không được tự động coi là operation thất bại; phải đối soát (reconcile) với trạng thái runtime thực tế.

## 7.7. Độ tin cậy của Agent

Yêu cầu với Agent:

- Tự động kết nối lại với exponential backoff và jitter.
- Heartbeat mỗi 30 giây.
- Đánh dấu offline sau một ngưỡng heartbeat bị lỡ có thể cấu hình.
- Tiếp tục stream event sau khi kết nối lại khi có thể.
- Timeout operation cục bộ.
- Buffer log có giới hạn.
- Tắt êm (graceful shutdown).
- Kiểm tra tương thích phiên bản.
- Xoay vòng chứng chỉ.

Agent không nên lưu secret dài hạn, không giới hạn của Control Plane.

## 7.8. Hợp đồng của Agentless Adapter

Cả hai cách triển khai Agent và SSH phải thỏa mãn một interface backend chung:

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

Các cách triển khai:

- AgentExecutor (MVP)
- SSHExecutor (P1)

Điều này giúp việc điều phối deployment độc lập với cơ chế kết nối.

---

# 8. Deployment Engine

Đây là miền nghiệp vụ quan trọng nhất của Unified Server.

## 8.1. Các loại deployment

### Loại A: Deploy bằng Dockerfile

Developer kết nối Git repository và cung cấp:

- Branch.
- Đường dẫn Dockerfile.
- Build context.
- Build argument.
- Image repository.
- Port của ứng dụng.
- Health check.
- Cấu hình runtime.

Luồng xử lý:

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

### Loại B: Deploy bằng Docker Compose

Developer cung cấp file Compose.

Cấu hình được hỗ trợ:

- Services.
- Images.
- Build definitions (P1; trong MVP mọi service Compose phải tham chiếu image).
- Networks.
- Volumes.
- Ports.
- Biến môi trường.
- Health check.
- Restart policy.
- Giới hạn tài nguyên.

Luồng xử lý:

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

Giới hạn của MVP:

- Mặc định không cho container privileged.
- Mặc định không cho host networking.
- Không cho bind mount host tùy ý khi chưa được phê duyệt tường minh.
- Mặc định không cho mount Docker socket.
- Không cho cấu hình external volume không giới hạn.
- Không tự động xóa persistent volume khi deploy lại.
- Không cho `cap_add`, `pid: host`, `ipc: host` hay ánh xạ device khi chưa được phê duyệt tường minh.
- Ứng dụng Compose chỉ deploy lên đúng một target (mục 8.8).

File Compose phải được parse và kiểm tra trước khi deploy. Chính sách được Control Plane kiểm tra trước khi tạo job và được Agent kiểm tra lại trước khi thực thi (mục 12.6).

## 8.2. Chiến lược build

Build Engine phải có một abstraction cho việc thực thi build:

```go
type BuildExecutor interface {
    Build(ctx context.Context, req BuildRequest) (*BuildResult, error)
    Cancel(ctx context.Context, buildID string) error
}
```

Cách triển khai ban đầu:

- BuildKit trên một VPS được bật vai trò builder (`servers.can_build`).
- Build image.
- Push image lên registry đi kèm hoặc một registry bên ngoài đã cấu hình.
- Lưu image digest bất biến.

Thiết kế đề xuất:

- Tách việc thực thi build khỏi việc thực thi deployment.
- Cho phép VPS builder và VPS runtime khác nhau.
- Không giả định bản thân Control Plane là môi trường build an toàn hay mở rộng được.
- Tránh đưa secret môi trường thô vào Docker build argument.
- Hỗ trợ secret lúc build bằng BuildKit secret mount.

Quy tắc builder trong MVP:

- Phải có ít nhất một server được bật vai trò builder. Khuyến nghị dùng một VPS builder riêng.
- Bật build trên server đang chạy workload Production cần opt-in tường minh cho từng server, vì build code không tin cậy trên host đó tương đương với chạy code đó trên host. Dashboard hiển thị cảnh báo cho các server như vậy.
- BuildKit chạy với giới hạn CPU và bộ nhớ để một build không thể làm đói tài nguyên của ứng dụng trên cùng host.
- Builder chỉ nhận Git credential ngắn hạn, chỉ đọc, giới hạn theo repository (ví dụ installation token của GitHub App). Git credential dài hạn không bao giờ rời khỏi Control Plane.
- Secret runtime của Production không bao giờ được gửi tới builder.
- Build không bao giờ chạy trên host của Control Plane.

## 8.3. Image Registry

Hỗ trợ:

- Docker Hub.
- GitHub Container Registry.
- Registry tương thích OCI nói chung.

Bản cài Control Plane có kèm một OCI registry tùy chọn (CNCF Distribution). Agent truy cập registry qua cùng đường outbound mà chúng dùng cho Control Plane, nên lần deploy đầu tiên không cần tài khoản registry bên ngoài.

Credential của registry phải được mã hóa khi lưu.

Agent nhận credential pull registry theo từng operation và truyền vào Docker Engine API (`X-Registry-Auth`). Agent không bao giờ ghi credential registry xuống đĩa.

Image tag nên bao gồm:

- Commit SHA.
- Phiên bản release.
- Tag dễ đọc (tùy chọn).

Deployment production nên dùng image digest.

## 8.4. Chiến lược deployment

Các chiến lược ban đầu:

### RECREATE

- Dừng service cũ.
- Khởi động service mới.
- Kiểm tra health.
- Đánh dấu deployment thành công.

Đơn giản nhưng có thể gây downtime. Mặc định cho ứng dụng Compose.

### START_FIRST

Deploy không downtime trên một VPS. Mặc định cho ứng dụng Dockerfile có định nghĩa health check.

- Khởi động container mới song song với container cũ.
- Kiểm tra health.
- Chuyển định tuyến Traefik sang container mới.
- Drain và dừng container cũ.

Nếu kiểm tra health thất bại, container cũ tiếp tục phục vụ traffic và deployment bị đánh dấu thất bại. START_FIRST không dùng được cho service publish port của host hoặc mount volume mà hai container không thể dùng chung an toàn.

### ROLLING

Dành cho nhiều VPS target. Mỗi target được cập nhật bằng START_FIRST nếu có thể, nếu không thì RECREATE:

- Deploy lên một target.
- Kiểm tra health.
- Chuyển sang target tiếp theo.
- Dừng khi lỗi theo chính sách đã cấu hình.

### BLUE_GREEN

Tính năng tương lai, chủ yếu cho ứng dụng Compose.

- Khởi động phiên bản ứng dụng mới song song với phiên bản cũ.
- Kiểm tra phiên bản mới.
- Chuyển định tuyến proxy.
- Giữ phiên bản cũ để rollback.

Không hứa zero downtime cho mọi cấu hình Docker Compose. Điều đó phụ thuộc vào kiến trúc ứng dụng, cách xử lý state, health check và reverse proxy.

## 8.5. State machine của deployment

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

Các trạng thái kết thúc bổ sung:

- CANCELLED
- PARTIALLY_SUCCEEDED
- TIMED_OUT

Deployment nhiều VPS phải theo dõi trạng thái riêng cho từng target.

## 8.6. Xử lý lỗi

Ví dụ:

| Lỗi | Cách xử lý |
|---|---|
| Git clone thất bại | Build thất bại, giữ lại log |
| Docker build thất bại | Build thất bại |
| Xác thực registry thất bại | Push thất bại, gửi thông báo |
| Agent offline | Retry kèm timeout |
| Kết nối SSH thất bại | Retry theo chính sách |
| Kiểm tra Compose thất bại | Từ chối trước khi deploy |
| Pull image thất bại | Target thất bại |
| Lệnh pre-deploy thất bại | Hủy trước khi chuyển traffic |
| Container khởi động thất bại | Thu thập log |
| Health check thất bại | Đánh dấu target thất bại |
| Rolling deployment thất bại | Dừng phần rollout còn lại |
| Rollback thất bại | Đánh dấu rollback thất bại và cảnh báo |

Deployment không được đánh dấu thành công chỉ vì Docker đã chấp nhận request tạo container.

## 8.7. Rollback

Rollback tạo một deployment mới tham chiếu tới một release bất biến trước đó.

Rollback không được sửa đổi các bản ghi release trong lịch sử.

Với deployment Dockerfile:

- Dùng lại image digest trước đó.
- Áp dụng lại cấu hình environment phù hợp.
- Deploy lại.

Với deployment Compose:

- Dùng lại Compose snapshot trước đó.
- Dùng lại các image digest trước đó.
- Khôi phục config snapshot trước đó.

Persistent volume không được tự động hoàn nguyên hay xóa.

## 8.8. Quy tắc multi-VPS (MVP)

- Deployment nhiều target chỉ được phép cho ứng dụng Dockerfile không có named volume hay bind mount host (service stateless).
- Ứng dụng Compose chỉ deploy lên đúng một target. Vì vậy các service có state như database và queue chạy trên một VPS duy nhất.
- Mỗi target chạy một bản sao hoàn chỉnh, độc lập của ứng dụng. Không có mạng private giữa các service trên các VPS khác nhau.
- Traffic giữa các target được phân phối bằng DNS (nhiều bản ghi A/AAAA) hoặc load balancer bên ngoài (mục 10).
- Deployment nhiều target chỉ SUCCEEDED khi mọi target được bật đều thành công. Nếu không, nó kết thúc ở PARTIALLY_SUCCEEDED hoặc FAILED theo chính sách rollout.

## 8.9. Đồng thời trong deployment

- Mỗi environment chỉ có tối đa một deployment đang hoạt động (từ BUILDING tới HEALTH_CHECKING). Một partial unique index bảo đảm điều này (mục 5.5).
- Deployment mới cho environment đang có deployment hoạt động sẽ được đưa vào hàng đợi.
- Khi một Git push kích hoạt deployment trong lúc một deployment cũ hơn do webhook kích hoạt cho cùng environment vẫn đang chờ, deployment cũ bị hủy vì đã bị thay thế. Deployment đang chạy không bao giờ bị hủy tự động.
- Git webhook được khử trùng lặp theo delivery ID (`deployments.trigger_reference`).

## 8.10. Lệnh pre-deploy

- Environment có thể định nghĩa một lệnh pre-deploy, ví dụ migration database.
- Lệnh chạy một lần cho mỗi deployment, trong một container dùng một lần từ image của release mới với cấu hình runtime của environment, trước khi chuyển traffic.
- Với deployment nhiều target, lệnh chỉ chạy trên target đầu tiên.
- Exit code khác 0 hoặc timeout sẽ hủy deployment trước khi chuyển traffic.
- Lệnh pre-deploy phải an toàn khi chạy nhiều lần. Nền tảng không rollback tác động của chúng.
- Lệnh chỉ chạy bên trong container từ chính image của ứng dụng, không bao giờ trên host, và chỉ theo đúng cấu hình của environment. Không có API để chạy lệnh tùy ý.

## 8.11. Rollback tự động

- Điều khiển theo từng environment bằng `auto_rollback` (mặc định bật).
- START_FIRST thất bại không cần rollback, vì container cũ vẫn phục vụ traffic.
- Trong ROLLING deployment, một target thất bại sẽ dừng rollout. Nếu bật `auto_rollback`, các target đã được cập nhật sẽ được deploy lại bằng release trước.
- Deployment thất bại chuyển sang ROLLING_BACK và liên kết tới một deployment mới có trigger type ROLLBACK (`rollback_of_deployment_id`). Nó trở thành ROLLED_BACK khi deployment đó thành công.
- Nếu không có release thành công nào trước đó, deployment thất bại mà không rollback.

---

# 9. Quản lý environment & cấu hình

## 9.1. Mô hình environment

Mỗi ứng dụng có thể có nhiều environment:

- Development.
- Staging.
- Production.

Mỗi environment bao gồm:

- Cấu hình branch.
- Deployment target.
- Biến môi trường.
- Secret.
- Cấu hình domain.
- Chính sách deployment.

## 9.2. Các loại biến

Mỗi biến có một kind và một cờ bí mật:

| Kind | Dùng ở | Ghi chú |
|---|---|---|
| RUNTIME | Runtime của container | Mặc định |
| BUILD_ARG | Build image (`--build-arg`) | Không được là secret; hiển thị trong lịch sử image |
| BUILD_SECRET | Build image (BuildKit secret mount) | Không bao giờ ghi vào layer của image |

`is_secret` điều khiển việc che giá trị và mức hiển thị qua API, độc lập với kind. Biến secret không thể có kind BUILD_ARG.

Không nhầm lẫn cấu hình lúc build với cấu hình lúc runtime.

## 9.3. Xử lý secret

Quy tắc:

- Mã hóa giá trị secret trước khi lưu vào database.
- Dùng envelope encryption.
- Giữ master encryption key bên ngoài PostgreSQL.
- Dùng encryption key có phiên bản.
- Không bao giờ trả secret dạng plaintext qua các API GET thông thường.
- Che giá trị secret trong log.
- Tránh log toàn bộ environment của process.
- Không bao giờ đưa secret vào Docker build argument; dùng biến BUILD_SECRET.
- Hỗ trợ xoay vòng secret.

Một bản cài sẵn sàng cho production nên hỗ trợ quản lý key bên ngoài ở bản phát hành sau.

---

# 10. Quản lý domain & SSL

Dùng reverse proxy trên mỗi VPS target có phục vụ domain.

Lựa chọn đề xuất cho MVP: Traefik, cấu hình qua file provider.

Trách nhiệm:

- Định tuyến HTTP.
- Terminate HTTPS.
- Cấp chứng chỉ ACME.
- Định tuyến tới container ứng dụng.
- Ánh xạ domain tới service.

Ví dụ:

```text
api.example.com
       |
       v
Traefik :443
       |
       v
Application Container :3000
```

Quy tắc cấu hình:

- Agent ghi các file cấu hình động của Traefik. Traefik không mount Docker socket và không đọc label của container.
- Mỗi VPS có một proxy network dùng chung. Chỉ service có domain mới tham gia network này; ngoài ra mỗi ứng dụng có Docker network riêng.
- Container ứng dụng không publish port của host. Traefik truy cập chúng qua proxy network.

Chứng chỉ:

- Domain chỉ có một target dùng ACME challenge HTTP-01.
- Domain được phục vụ bởi nhiều target cần ACME challenge DNS-01 qua một DNS provider được hỗ trợ (Cloudflare trước tiên). Với HTTP-01, việc xác thực có thể tới một target không phải nơi đã yêu cầu chứng chỉ.
- Trong MVP, mỗi target tự lấy chứng chỉ riêng. Cấp chứng chỉ tập trung là cải tiến về sau.

Traffic qua nhiều VPS:

- MVP không cân bằng tải giữa các VPS. Người dùng trỏ nhiều bản ghi DNS tới các target hoặc đặt load balancer bên ngoài phía trước.
- DNS round-robin không nhận biết health. Tài liệu phải nêu rõ giới hạn này.

Yêu cầu MVP:

- Xác thực quyền sở hữu domain khi phù hợp.
- Hướng dẫn cấu hình DNS.
- Cấp chứng chỉ HTTPS.
- Gia hạn chứng chỉ.
- Cấu hình định tuyến.
- Xóa domain.
- Kiểm tra health của deployment.

Không giả định mọi VPS đều nhận được kết nối inbound public. VPS sau NAT vẫn quản lý được và chạy được worker, nhưng không thể phục vụ domain public nếu không có port inbound 80/443 hoặc tunnel bên ngoài. Ghi tài liệu về các port cần thiết và hỗ trợ cấu hình reverse proxy tùy chỉnh sau này.

---

# 11. Giám sát & vận hành

## 11.1. Metric của VPS

Thu thập:

- Mức dùng CPU.
- Mức dùng bộ nhớ.
- Mức dùng đĩa.
- Thông lượng mạng.
- Uptime.
- Tình trạng kết nối của Agent.
- Tình trạng Docker daemon.

## 11.2. Metric của ứng dụng

Thu thập:

- Trạng thái container.
- CPU của container.
- Bộ nhớ của container.
- Số lần container restart.
- Trạng thái health của container.
- Phiên bản image.
- Phiên bản deployment.

## 11.3. Log

Hỗ trợ:

- Log build.
- Log deployment.
- stdout/stderr của container.
- Log operation của Agent.
- Audit event.

Log phải được stream qua WebSocket tới người dùng có quyền.

Áp dụng giới hạn thời gian lưu và tránh lưu secret.

## 11.4. Health check

Hỗ trợ:

- Docker health check.
- HTTP health endpoint.
- Kiểm tra kết nối TCP.
- Timeout khởi động.
- Số lần retry.
- Thời gian ân hạn (grace period).

Deployment chỉ thành công sau khi đạt các tiêu chí health đã cấu hình.

## 11.5. Thu thập và lưu trữ

- Agent đẩy metric host mỗi 15 giây và metric container mỗi 30 giây qua kết nối hiện có.
- MVP: Control Plane chỉ giữ giá trị mới nhất và một cửa sổ ngắn trong bộ nhớ cho biểu đồ live. Metric thô không được ghi vào PostgreSQL.
- P1: dữ liệu tổng hợp theo phút được lưu trong PostgreSQL 30 ngày, phục vụ biểu đồ lịch sử và cảnh báo cơ bản.

---

# 12. Đặc tả bảo mật

Bảo mật là yêu cầu cốt lõi của sản phẩm vì nền tảng điều khiển Docker trên các server từ xa.

Không kiến trúc nào bảo đảm an toàn tuyệt đối. Mục tiêu là khiến mỗi loại xâm nhập khó nhất có thể, giới hạn phạm vi ảnh hưởng của nó, và nêu thẳng các rủi ro còn lại trong threat model cũng như tài liệu cài đặt.

Thứ tự ưu tiên bảo mật. Khi các yêu cầu mâu thuẫn, ưu tiên cao hơn thắng:

1. **Cô lập organization và RBAC:** không user nào điều khiển được server của organization khác (12.3).
2. **PKI và mTLS:** không ai giả mạo được Agent (7.2, 12.4).
3. **Cô lập đặc quyền của Agent:** hạn chế thiệt hại khi Agent bị chiếm quyền (12.4).
4. **Phân quyền operation:** Control Plane không bao giờ trở thành remote shell không kiểm soát (7.4, 12.4, 12.6).
5. **Mã hóa secret và audit:** bảo vệ credential và truy vết mọi hành động nhạy cảm (9.3, 12.8).
6. **Xoay vòng chứng chỉ và cập nhật có chữ ký:** giữ an toàn cho các bản cài chạy lâu dài (7.2, 12.4).

Các lớp bảo mật, từ người dùng xuống tới container runtime:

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

Các nguyên tắc không thể thương lượng. Mọi thay đổi thiết kế hay code phá vỡ một trong số này đều bị từ chối:

1. **Mặc định không có remote shell.** Không API nào chạy lệnh shell tùy ý trên host. Container exec (P1) mặc định tắt và chỉ mở shell bên trong container ứng dụng (6.9).
2. **CA tách biệt khỏi Control Plane.** Key ký của CA không bao giờ nằm trong container API hay database; chỉ Certificate Signer giữ nó (3.2, 12.10).
3. **Mỗi Agent có danh tính riêng.** Chứng chỉ của nó gắn với một server ID và hỗ trợ thu hồi, gia hạn (7.2).
4. **Operation chịu sự quản lý của chính sách.** Quyền phụ thuộc vào loại operation, environment và server (12.11).
5. **Binary Agent có chữ ký.** Chỉ cài binary có chữ ký hợp lệ, và bản cập nhật có thể rollback (12.4, 15.3).

## 12.1. Threat model

| Mối đe dọa | Biện pháp giảm thiểu chính |
|---|---|
| Control Plane bị chiếm quyền | Agent tự thực thi chính sách; allowlist operation trên Agent; không có API chạy lệnh tùy ý; CA key chỉ do Certificate Signer riêng giữ (3.2); không thể đẩy binary Agent không có chữ ký (12.4) |
| Binary Agent độc hại | Release được ký bằng key Ed25519 do release pipeline giữ, không bao giờ do Control Plane giữ; installer và các Agent đã cài xác minh chữ ký với public key đã pin; giữ binary trước đó để rollback |
| Agent bị chiếm quyền (thực thi code trong process Agent) | Không thể ngăn chặn, chỉ có thể khoanh vùng: qua Docker, Agent tương đương root trên VPS của chính nó. Chứng chỉ riêng cho từng server; Agent không bao giờ nhận secret của server khác; thu hồi; service user không phải root với systemd sandboxing; không có port lắng nghe (12.4) |
| Chứng chỉ Agent hết hạn | Tự động gia hạn ở 2/3 thời hạn 30 ngày (MVP); nếu không thì đăng ký lại bằng token dùng một lần mới |
| Credential SSH bị đánh cắp (P1) | Envelope encryption; user deployment riêng không phải root; xoay vòng key |
| Chứng chỉ Agent bị đánh cắp | Chứng chỉ 30 ngày; kiểm tra thu hồi ở mọi kết nối; private key được tạo và giữ trên VPS |
| Git repository hoặc Dockerfile độc hại | Chỉ build trên builder server; timeout và giới hạn tài nguyên khi build; không có secret production khi build |
| Cấu hình Compose độc hại | Cả Control Plane và Agent đều kiểm tra chính sách; cần phê duyệt tường minh cho các tùy chọn nguy hiểm |
| Thực thi container trái phép | Container exec là quyền được cấp riêng, có audit (P1) |
| Truy cập dữ liệu chéo organization | Giới hạn `organization_id` trong mọi truy vấn; kiểm tra phân quyền theo từng resource |
| Rò rỉ secret qua log | Che giá trị trong log; API liệt kê không bao giờ trả secret; không dump toàn bộ environment |
| VPS bị chiếm quyền | Danh tính Agent giới hạn trong một server; Agent không bao giờ nhận secret của server khác; thu hồi |
| Message Agent bị replay hoặc giả mạo | mTLS; message ID và idempotency key; kiểm tra timestamp |
| Cross-site WebSocket hijacking | Kiểm tra `Origin` khi handshake WebSocket; session đã xác thực |

## 12.2. Xác thực

- Hash mật khẩu an toàn bằng Argon2id.
- Session cookie an toàn.
- Chống CSRF cho session dựa trên cookie.
- Giới hạn tốc độ.
- Hạn chế số lần thử đăng nhập.
- Session hết hạn.
- Thu hồi session.
- Administrator đầu tiên được tạo qua luồng setup một lần; không có credential mặc định.
- MFA TOTP tùy chọn.

OIDC có thể thêm sau khi xong luồng xác thực cốt lõi.

## 12.3. Phân quyền

Các vai trò ban đầu:

| Vai trò | Quyền |
|---|---|
| Owner | Toàn quyền với organization |
| Admin | Quản lý server, project, user |
| Developer | Quản lý và deploy các ứng dụng được giao (deploy lên environment được bảo vệ cần binding tường minh, P1) |
| Operator | Restart, stop, start và xem log ứng dụng; không đổi cấu hình hay deploy được |
| Viewer | Chỉ đọc |

Phân quyền phải hỗ trợ quyền theo từng resource:

- Organization.
- Project.
- Application.
- Environment.
- Server.
- Deployment.

Không bao giờ dựa vào việc ẩn/hiện trên frontend để kiểm soát truy cập.

Phân quyền ở backend là bắt buộc cho mọi resource và operation.

MVP: vai trò organization cộng với role binding theo project. P1: binding theo team, binding theo environment và server, và environment được bảo vệ.

## 12.4. Bảo mật Agent

- Danh tính riêng cho mỗi Agent.
- Mutual TLS.
- Thu hồi chứng chỉ.
- Gia hạn chứng chỉ (MVP): tự động ở 2/3 thời hạn 30 ngày qua `/agent/v1/renew`.
- Registration token dùng một lần.
- Kiểm tra message chặt chẽ.
- Allowlist operation.
- Timeout operation.
- Giới hạn tốc độ.
- Chống replay.
- Giới hạn kích thước output.
- Kiểm tra phiên bản.
- Thực thi chính sách cục bộ độc lập với Control Plane.
- Private key được tạo trên VPS; chứng chỉ có hiệu lực 30 ngày.
- Binary có chữ ký (MVP): release Agent được ký bằng key Ed25519 do release pipeline giữ, không bao giờ do Control Plane giữ. Installer xác minh chữ ký trước khi cài hoặc nâng cấp và dừng lại nếu xác minh thất bại.
- Tự cập nhật có rollback (P1): Agent xác minh chữ ký với public key đã pin lúc cài, giữ binary trước đó, và tự rollback nếu phiên bản mới không kết nối lại và qua health check trong 5 phút.

Agent không được để lộ API thực thi lệnh tùy ý hay lắng nghe trên bất kỳ port mạng nào. Vì dùng Docker socket, Agent tương đương root trên VPS của nó.

### Cô lập đặc quyền của Agent

Phải tách biệt hai mối đe dọa khác nhau:

- **Control Plane bị chiếm quyền.** Allowlist operation và chính sách cục bộ của Agent từ chối mọi thứ nằm ngoài các operation và tùy chọn container được phép. Control Plane bị chiếm quyền không thể chạy lệnh tùy ý hay khởi động container privileged thông qua Agent.
- **Process Agent bị chiếm quyền**, ví dụ qua lỗi remote code execution trong Agent. Agent giữ Docker socket, nên trên VPS của nó thực chất là root: nó có thể tự khởi động container privileged. Điều này không thể ngăn chặn, chỉ có thể khoanh vùng trong đúng VPS đó.

Biện pháp khoanh vùng (MVP):

- Agent chạy dưới một system user riêng không phải root (`unified-agent`) thuộc nhóm `docker`. Điều này không giới hạn những gì Agent làm được qua Docker, nhưng một lỗi nằm ngoài code path Docker không trực tiếp cho quyền root, và process Agent không thể ghi vào binary hay file chính sách cục bộ thuộc sở hữu root nếu không đi qua Docker.
- Unit systemd áp dụng sandboxing: `NoNewPrivileges=yes`, `ProtectSystem=strict`, `ProtectHome=yes`, `PrivateTmp=yes`, `ReadWritePaths=/var/lib/unified-agent`, `CapabilityBoundingSet=` (không capability nào), và `RestrictAddressFamilies=AF_UNIX AF_INET AF_INET6`.
- Thư mục state `/var/lib/unified-agent` (private key, chứng chỉ, cấu hình động Traefik) có mode 0700; file private key có mode 0600.
- Mỗi Agent có chứng chỉ riêng và không bao giờ nhận credential hay secret của server khác.
- Thu hồi Agent sẽ đóng kết nối đang hoạt động của nó và từ chối mọi lần kết nối sau đó.

Về sau: hỗ trợ rootless Docker để giảm phạm vi mà Agent bị chiếm quyền có thể chạm tới.

## 12.5. Bảo mật SSH (P1)

- Xác thực SSH host key (tin tưởng ở lần đầu kèm xác nhận fingerprint; chặn khi không khớp).
- Hỗ trợ user deployment riêng.
- Mã hóa private key khi lưu.
- Không bao giờ log credential.
- Ghi rõ trong tài liệu rằng quyền truy cập Docker tương đương root; quy tắc sudo hạn chế không giới hạn được điều này.
- Tránh đăng nhập bằng root.
- Hỗ trợ xoay vòng key.
- Áp dụng timeout cho kết nối SSH.

## 12.6. Bảo mật Docker

Nguyên tắc quan trọng:

**Quyền truy cập Docker daemon thực chất là quyền truy cập đặc quyền vào host.**

Do đó:

- Không bao giờ public Docker TCP 2375.
- Hạn chế quyền truy cập Docker socket.
- Nói thẳng: cài Agent đồng nghĩa với trao cho nó quyền điều khiển tương đương root trên VPS qua Docker socket. Tài liệu cài đặt nêu rõ điều này, và màn hình "Add server" hiển thị cảnh báo ngay cạnh lệnh cài đặt.
- Ở chế độ Agent, Agent là thành phần duy nhất của Unified Server truy cập Docker socket cục bộ (Traefik dùng file provider). Chế độ SSH buộc phải cho user deployment quyền truy cập Docker.
- Agent thực thi một file chính sách cục bộ (thuộc sở hữu root, Control Plane không sửa được) từ chối container privileged, host networking, host PID/IPC, mount Docker socket, và bind mount host nằm ngoài allowlist.
- Kiểm tra chế độ privileged.
- Kiểm tra mount host.
- Hạn chế mount Docker socket.
- Áp dụng giới hạn tài nguyên.
- Không tin tưởng file Compose từ repository không tin cậy.
- Yêu cầu phê duyệt cấp cao cho các cấu hình nguy hiểm.

## 12.7. Bảo mật build

Build một repository tùy ý tương đương với thực thi code không tin cậy.

Yêu cầu:

- Môi trường build cô lập.
- Hạn chế truy cập mạng khi khả thi.
- Timeout build.
- Giới hạn tài nguyên.
- Không truy cập secret production khi build.
- BuildKit secret mount cho các build secret được phép.
- Credential registry giới hạn trong các repository cần thiết.
- Theo dõi image digest.
- Quét lỗ hổng tùy chọn ở các bản phát hành sau.

## 12.8. Audit

Ghi lại:

- Đăng nhập của user.
- Đăng ký server.
- Cài đặt và thu hồi Agent.
- Thay đổi credential.
- Thay đổi biến môi trường.
- Tạo deployment.
- Hủy deployment.
- Rollback.
- Thao tác trên container.
- Thay đổi quyền.
- Thay đổi domain.

Bản ghi audit chỉ được thêm (append-only): database role của ứng dụng chỉ có quyền INSERT và SELECT trên `audit_events`.

## 12.9. Bảo mật web và API

- Kiểm tra header `Origin` khi handshake WebSocket.
- Content Security Policy, cookie Secure và SameSite, HSTS.
- Phân quyền lại các subscription WebSocket đang hoạt động khi quyền thay đổi; đóng kết nối khi session bị thu hồi.
- API token (P1) được lưu dạng hash, có phạm vi và có thể hết hạn.

## 12.10. Quản lý key và khôi phục

- Master encryption key được cung cấp dưới dạng file mount vào container API và worker. Private key của Agent CA chỉ được mount vào container signer; nó không bao giờ nằm trong container API hay database (KMS hoặc HSM bên ngoài ở bản phát hành sau).
- Mất master key khiến mọi secret đã lưu không thể khôi phục. Mất CA key buộc phải đăng ký lại mọi Agent.
- Tài liệu cài đặt phải có quy trình sao lưu gồm PostgreSQL, master key và CA key, lưu tách biệt với nhau.
- Xoay vòng master key chỉ bọc lại (re-wrap) các data key mà không mã hóa lại mọi payload (envelope encryption).

## 12.11. Phân quyền operation

Mọi operation gửi tới Agent đều đi qua một lớp phân quyền duy nhất trong Control Plane trước khi được gửi đi, bất kể do user, API token, Git webhook hay tự động hóa kích hoạt. Không gì tới được Agent mà không qua lớp này.

Các bước kiểm tra, theo thứ tự:

1. **Allowlist:** loại operation tồn tại trong protocol (7.4). Không có operation chạy lệnh chung chung.
2. **Policy:** principal được phép thực hiện loại operation này trên environment và server này (xem mô hình chính sách bên dưới).
3. **Kiểm tra payload:** payload khớp với schema có phiên bản của loại operation, và các tùy chọn container qua được chính sách deployment (8.1, 12.6).
4. **Idempotency:** operation mang một ID duy nhất và một idempotency key (7.6).
5. **Chính sách phê duyệt:** các operation cần phê duyệt phải chờ được phê duyệt (P2).

Agent tự lặp lại bước 1 và 3 trước khi thực thi (12.4, 12.6).

Mô hình chính sách: một quyết định là hàm của (principal, loại operation, environment, server). Mỗi loại operation ánh xạ tới một permission action, ví dụ `deployment.create` hoặc `service.restart`.

| Bản phát hành | Các chiều chính sách được thực thi |
|---|---|
| MVP | Loại operation × vai trò organization và role binding theo project |
| P1 | Binding theo environment và server; environment được bảo vệ, nơi chỉ các vai trò được bind tường minh mới được deploy |
| P2 | Quy tắc phê duyệt theo loại operation và environment, ví dụ cần người thứ hai cho deployment Production |

Các trigger không phải con người cũng bị kiểm tra: Git webhook chỉ deploy được lên environment có bật auto-deploy và được ghi lại với trigger type `GIT_WEBHOOK`; API token bị giới hạn trong phạm vi của chúng (P1).

---

# 13. Kiến trúc thông tin frontend

## 13.1. Điều hướng chính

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

Hiển thị:

- Tổng số VPS.
- VPS online.
- VPS offline.
- Tổng số ứng dụng.
- Container đang chạy.
- Deployment thất bại.
- Deployment gần đây.
- Event hạ tầng gần đây.

## 13.3. Chi tiết ứng dụng

Các tab:

- Overview.
- Deployments.
- Runtime.
- Logs.
- Domains.
- Environment.
- Settings.

## 13.4. Chi tiết deployment

Hiển thị:

- Trạng thái deployment.
- Git commit.
- Image digest.
- Log build.
- Danh sách VPS target.
- Trạng thái thực thi theo từng target.
- Kết quả health check.
- Chi tiết lỗi.
- Thao tác rollback.

## 13.5. Chi tiết server

Hiển thị:

- Hostname và IP.
- Chế độ kết nối.
- Trạng thái Agent.
- CPU / RAM / Disk.
- Phiên bản Docker.
- Container đang chạy.
- Các ứng dụng chạy trên server này.
- Các operation gần đây.

---

# 14. Cấu trúc repository

Dùng monorepo.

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

Ban đầu giữ các module bên trong một ứng dụng Go duy nhất.

Dùng một Go module duy nhất ở gốc repository (bao gồm `apps/api`, `agent` và `packages/protocol`) và pnpm workspaces cho các package TypeScript.

Process API và worker riêng biệt có thể dùng chung codebase đã biên dịch và database.

---

# 15. Kiến trúc triển khai

## 15.1. Cài đặt Control Plane

Bản thân nền tảng nên cài được bằng Docker Compose.

Các service ban đầu:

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

API và worker có thể là các process riêng nhưng nên dùng chung codebase và các module miền.

Không bắt người dùng cài Redis hay message broker cho lần triển khai đầu tiên.

Master encryption key được mount vào `unified-api` và `unified-worker`, còn Agent CA key chỉ mount vào `unified-signer`, dưới dạng file từ host. Không key nào được lưu trong database hay ghi vào file Compose (mục 12.10).

## 15.2. Cài đặt trên VPS được quản lý

Chế độ Agent:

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

Chế độ agentless (P1):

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

## 15.3. Cài đặt Agent (binary native + systemd)

Agent là một binary Go tĩnh duy nhất, cài trực tiếp trên VPS và được systemd giám sát. Agent không được phân phối dưới dạng container image vì:

- Agent tự quản lý Docker. Nếu chạy trong container, nó sẽ dừng mỗi khi Docker daemon restart hoặc được nâng cấp, và không thể báo cáo rằng Docker đang ngừng.
- systemd cung cấp restart khi lỗi, sandboxing theo yêu cầu ở mục 12.4, và log trong journald.
- Binary tĩnh không có phụ thuộc runtime nào trên VPS.

Yêu cầu: Linux có systemd (Ubuntu 22.04/24.04, Debian 12; RHEL-compatible 9 ở mức cố gắng), amd64 hoặc arm64, Docker Engine 24+ với plugin Compose. Các bản phân phối không có systemd (ví dụ Alpine với OpenRC) không được hỗ trợ trong MVP.

### Bố cục file

| Đường dẫn | Owner và mode | Nội dung |
|---|---|---|
| `/usr/local/bin/unified-agent` | root:root 0755 | Binary Agent |
| `/etc/unified-agent/agent.yaml` | root:unified-agent 0640 | URL Control Plane và fingerprint chứng chỉ CA |
| `/etc/unified-agent/policy.yaml` | root:root 0644 | Chính sách deployment cục bộ (12.6); Agent đọc được nhưng không sửa được |
| `/var/lib/unified-agent/` | unified-agent 0700 | Private key (0600), chứng chỉ, chứng chỉ CA, ID các operation gần đây, cấu hình động Traefik |
| `/etc/systemd/system/unified-agent.service` | root:root 0644 | Unit systemd |

### Luồng cài đặt

1. Administrator bấm "Add server". Dashboard hiển thị lệnh cài đặt kèm registration token dùng một lần có hiệu lực 1 giờ, và cảnh báo về đặc quyền Docker (12.6).
2. Administrator chạy lệnh trên VPS:

   ```sh
   curl -fsSL https://<control-plane>/agent/v1/install.sh | sudo UNIFIED_TOKEN=<token> sh
   ```

   Token chỉ dùng một lần và có hạn, nên vô hại sau khi cài xong, dù nó vẫn còn trong shell history.
3. Script cài đặt:
   - kiểm tra systemd, kiến trúc và phiên bản Docker Engine;
   - tạo system user `unified-agent` (không login shell, không home directory) và thêm vào nhóm `docker`;
   - tải binary và chữ ký cho kiến trúc tương ứng từ Control Plane, và xác minh chữ ký Ed25519 với release public key nhúng trong script; quá trình cài dừng lại nếu xác minh thất bại;
   - ghi `agent.yaml`, `policy.yaml` và unit systemd;
   - chạy `unified-agent register` dưới user `unified-agent`: Agent tự tạo private key và CSR tại chỗ, rồi đổi chúng cùng token lấy chứng chỉ;
   - enable và khởi động service.
4. Agent kết nối tới Control Plane và server chuyển sang ONLINE.

VPS chỉ cần HTTPS outbound tới Control Plane, nơi phục vụ cả script cài đặt lẫn binary. Binary luôn khớp với phiên bản của Control Plane.

Control Plane chỉ phân phối binary; nó không thể ký binary. Vì bản thân script cài đặt do Control Plane phục vụ, tài liệu công bố fingerprint của release public key để administrator kiểm tra script trước khi chạy. Agent đã cài sẽ pin key này, nên các lần nâng cấp sau vẫn xác minh được ngay cả khi Control Plane bị chiếm quyền.

### Unit systemd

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

Unit dùng `After=docker.service` mà không có `Requires=`: khi Docker dừng, Agent vẫn chạy và báo cáo rằng Docker daemon không khả dụng.

### Vận hành

- **Log:** `journalctl -u unified-agent`.
- **Nâng cấp:** MVP: chạy lại script cài đặt với `--upgrade`; script xác minh chữ ký, giữ danh tính của Agent, giữ binary trước đó, thay binary và restart service. `--rollback` khôi phục binary trước đó. P1: tự cập nhật có chữ ký với rollback tự động (12.4).
- **Gỡ cài đặt:** script cài đặt với `--uninstall` dừng service và xóa unit, binary, cấu hình, state và user. Gỡ cài đặt không thu hồi Agent; administrator cần thu hồi thêm trên dashboard.

### Phát triển cục bộ

Docker Desktop khó chạy systemd. Khi phát triển hằng ngày, chạy `unified-agent run` ở foreground trong một container Linux trên Compose network, có mount Docker socket. Kiểm thử script cài đặt và unit systemd thật trên một VM Linux (ví dụ Multipass hoặc Lima) trước mỗi bản phát hành.

---

# 16. Roadmap MVP

Các phase là các lát cắt dọc (vertical slice): mỗi phase kết thúc bằng một luồng công việc chạy được và demo được. Phase 0–3 tạo thành MVP và hoàn thành mọi module P0 (mục 2.1). Phase 4 hoàn thiện bản production đầu tiên (P1).

## Phase 0 — Nền tảng và Security Baseline

Sản phẩm bàn giao:

- Monorepo, backend Go, frontend React.
- PostgreSQL với migration; job queue River.
- Luồng setup một lần cho administrator đầu tiên.
- Xác thực: Argon2id, session, chống CSRF, hạn chế số lần đăng nhập.
- Organization mặc định; vai trò organization và role binding theo project.
- Dịch vụ envelope encryption với master key nằm ngoài PostgreSQL.
- Audit log chỉ thêm (append-only).
- Cài đặt bằng Docker Compose.
- CI pipeline cơ bản.

Tiêu chí nghiệm thu:

- Người dùng cài được Control Plane và tạo administrator đầu tiên mà không có credential mặc định.
- Người dùng đăng nhập và tạo được project.
- Secret đã lưu được mã hóa; plaintext không bao giờ xuất hiện trong database hay log.
- Đăng nhập và tạo project xuất hiện trong audit log.

## Phase 1 — Deployment đầu tiên (lát cắt dọc của mục 20)

Sản phẩm bàn giao:

- Server inventory (tạo, liệt kê, cập nhật, xóa server).
- Đăng ký Agent (token dùng một lần, CSR, CA nội bộ trong process signer riêng), Agent Gateway mTLS, heartbeat, tự động gia hạn chứng chỉ, thu hồi.
- Lớp phân quyền operation (12.11): allowlist, chính sách theo loại operation và vai trò, kiểm tra payload, idempotency.
- Allowlist operation trên Agent được thực thi ngay từ bản Agent đầu tiên: loại operation không xác định bị từ chối.
- Agent tự thực thi chính sách.
- Agent được cài native dưới dạng systemd service không phải root có sandboxing, qua script cài đặt và binary có chữ ký được xác minh trước khi cài (12.4, 15.3); màn hình cài đặt hiển thị cảnh báo đặc quyền Docker (12.6).
- Audit event cho đăng ký server và cho cài đặt, đăng ký, thu hồi Agent (12.8).
- Phát hiện Docker runtime.
- Tích hợp GitHub repository.
- Cấu hình ứng dụng Dockerfile và environment, bao gồm secret.
- Build trên VPS builder bằng BuildKit; push lên registry đi kèm.
- Deployment job, protocol operation của Agent, state machine deployment, log deployment.
- Health check.

Tiêu chí nghiệm thu:

- Một ứng dụng Node.js từ GitHub repository được build và deploy lên một VPS do Agent quản lý, và qua health check.
- Agent không mở port nào; container ứng dụng không publish host port.
- Log build và deployment được stream live.
- Health check thất bại đánh dấu deployment là FAILED.
- Agent từ chối loại operation không có trong allowlist.
- Chứng chỉ Agent tự gia hạn trước khi hết hạn (kiểm chứng bằng thời hạn ngắn khi test).
- Agent đã bị thu hồi không thể kết nối lại.
- Installer từ chối binary có chữ ký không hợp lệ.
- Container API không truy cập được private key của CA.

## Phase 1.5 — Network & Ingress

Gom mọi thứ về network vào một phase. Chỉ cần Phase 1 deploy được container, nên làm song song được với phần GitHub và build của Phase 1.

Sản phẩm bàn giao:

- Network do Agent quản lý cho từng environment (một network cho ứng dụng, một network ingress cho service có domain); ứng dụng trên cùng VPS bị cô lập với nhau (mục 10).
- Pool địa chỉ cho network do Agent tạo; Agent chỉ sửa network có label của Unified Server.
- Chính sách cục bộ chặn publish host port (Docker bỏ qua UFW; mục 12.6).
- "Serve domains": Agent tự cài và giám sát Traefik theo phiên bản ghim trong binary Agent; báo xung đột nếu port 80/443 đã bị chiếm.
- Traefik trên VPS target (file provider); domain tùy chỉnh với chứng chỉ HTTP-01; kiểm tra DNS trước khi xin chứng chỉ.
- Tài liệu firewall và VPS sau NAT.

Tiêu chí nghiệm thu:

- Một ứng dụng Node.js từ GitHub repository chạy online tại domain tùy chỉnh có HTTPS trên một VPS do Agent quản lý.
- VPS không mở port inbound nào ngoài 80/443 cho ứng dụng; Agent không mở port nào.
- Một ứng dụng không kết nối được tới container của ứng dụng khác trên cùng VPS.
- Service yêu cầu publish host port bị Control Plane từ chối, và cũng bị Agent từ chối khi bỏ qua bước kiểm tra của Control Plane.

Network riêng giữa các VPS vẫn ngoài phạm vi MVP (mục 1.4).

## Phase 2 — Multi-VPS, Compose và zero-downtime

Sản phẩm bàn giao:

- Nhiều deployment target; chiến lược ROLLING cho ứng dụng Dockerfile.
- Chiến lược START_FIRST (zero-downtime trên một VPS).
- Ứng dụng Compose trên một target, có kiểm tra chính sách.
- Trạng thái thực thi theo từng target và xử lý PARTIALLY_SUCCEEDED.
- Khóa deployment theo environment; thay thế các deployment webhook đang chờ.
- Tự động deploy qua Git webhook.
- Chứng chỉ DNS-01 cho domain nhiều target.
- Lệnh pre-deploy.

Tiêu chí nghiệm thu:

- Ba VPS được đăng ký bằng Agent, trong đó một VPS nằm sau NAT và không mở port inbound nào.
- Một ứng dụng Dockerfile được rollout lên hai VPS; target thứ hai thất bại sẽ dừng rollout.
- Ứng dụng trên một VPS được deploy lại mà không mất request nào.
- Một ứng dụng Compose nhiều service được deploy lên một VPS.
- File Compose có `privileged: true` hoặc mount Docker socket bị Control Plane từ chối, và cũng bị Agent từ chối khi bỏ qua bước kiểm tra của Control Plane trong test.

## Phase 3 — Vận hành và release

Sản phẩm bàn giao:

- Liệt kê container, log và metric live.
- Restart / stop / start / redeploy.
- Lịch sử release và rollback; chính sách rollback tự động.
- Metric host live.
- Event WebSocket có phân quyền và kiểm tra `Origin`.

Tiêu chí nghiệm thu:

- Developer vận hành được ứng dụng mà không cần SSH.
- Developer xem được log runtime và metric live.
- Developer rollback được về release trước; rollback được ghi lại như một deployment mới.
- Viewer không thể deploy, restart hay đọc giá trị secret.

## Phase 4 — Bản production đầu tiên (P1)

Sản phẩm bàn giao:

- Team; phân quyền theo environment và server; environment được bảo vệ.
- API token cho CI.
- Chế độ SSH không cần agent.
- Container exec (có đặc quyền, có audit).
- Lịch sử metric và cảnh báo cơ bản.
- Thông báo.
- Agent tự cập nhật với xác minh chữ ký và rollback tự động.
- Quy trình sao lưu và khôi phục Control Plane (database, master key, CA key).
- Gia cố bảo mật và tài liệu.

Tiêu chí nghiệm thu:

- CI pipeline deploy bằng API token có phạm vi.
- Chỉ các vai trò được phép mới deploy được lên environment Production được bảo vệ.
- Server không có Agent vẫn deploy được qua SSH.
- Control Plane khôi phục được trên host mới từ các bản sao lưu theo tài liệu, và các Agent hiện có kết nối lại mà không cần đăng ký lại.

---

# 17. Definition of Done của MVP

Một bản phát hành đạt chuẩn MVP khi Phase 0–3 hoàn tất và luồng công việc sau chạy được từ đầu đến cuối:

1. Cài Unified Server bằng Docker Compose.
2. Tạo administrator đầu tiên qua luồng setup (không có credential mặc định).
3. Đăng ký ba VPS bằng Agent, ít nhất một VPS nằm sau NAT và không mở port inbound nào.
4. Kết nối một GitHub repository.
5. Tạo ứng dụng dùng Dockerfile.
6. Tạo ứng dụng dùng Docker Compose.
7. Cấu hình environment Development và Production.
8. Cấu hình secret và biến môi trường; giá trị secret được che trong UI và API.
9. Build image và push lên registry đi kèm; release ghi lại image digest.
10. Deploy ứng dụng Dockerfile lên hai VPS bằng chiến lược ROLLING.
11. Deploy ứng dụng Compose lên một VPS.
12. Phục vụ ứng dụng trên domain tùy chỉnh có HTTPS.
13. Deploy lại ứng dụng bằng START_FIRST mà không downtime.
14. Stream log build và deployment.
15. Xem trạng thái ứng dụng, trạng thái container và metric VPS cơ bản.
16. Restart và deploy lại ứng dụng.
17. Rollback về một release bất biến trước đó.
18. Kiểm tra health ứng dụng sau khi deploy; health check thất bại không bao giờ cho ra SUCCEEDED.
19. Từ chối file Compose yêu cầu chế độ privileged hoặc mount Docker socket.
20. Bảo đảm user không có quyền không thể thực hiện các operation bị hạn chế.
21. Bảo đảm Docker API không bị lộ và Agent không mở port lắng nghe nào.
22. Hiển thị deployment, thay đổi secret và đăng ký server trong audit log.

---

# 18. Nguyên tắc kỹ thuật

## 18.1. Kiến trúc

- Ưu tiên modular monolith.
- Tách logic miền khỏi tầng transport và persistence.
- Adapter Agent và SSH cùng triển khai một interface thực thi.
- Deployment engine không được phụ thuộc vào một cơ chế kết nối cụ thể.
- Dùng interface ở các ranh giới tích hợp, không phải ở mọi nơi.
- Giữ transaction database ngắn.
- Dùng job bất đồng bộ cho các operation chạy lâu.

## 18.2. Độ tin cậy

- Job idempotent.
- State machine tường minh.
- Retry có giới hạn.
- Timeout cho operation.
- Đối soát (reconciliation) deployment.
- Agent kết nối lại.
- Tắt êm (graceful shutdown).
- Log có cấu trúc.
- Correlation ID.

## 18.3. Toàn vẹn dữ liệu

- Release bất biến.
- Theo dõi image digest.
- Snapshot cấu hình có phiên bản.
- Bản ghi audit.
- Database migration.
- Chính sách dọn dẹp tường minh.

## 18.4. Hiệu năng

- Phân trang cho danh sách resource.
- WebSocket cho event realtime.
- Nạp metric theo lô.
- Thời gian lưu log.
- Tránh ghi PostgreSQL tần suất cao cho metric thô.
- Dùng dữ liệu tổng hợp cho các view metric lịch sử.

## 18.5. Khả năng mở rộng

Các điểm mở rộng trong tương lai:

- Thêm Git provider.
- Thêm OCI registry.
- Thêm reverse proxy.
- Thêm build executor.
- Thêm chiến lược deployment.
- Thêm server runtime.
- Tích hợp Kubernetes tùy chọn ở một phiên bản major trong tương lai.

---

# 19. Điểm khác biệt của sản phẩm

Unified Server không nên cố sao chép mọi tính năng của Termix, Portainer, Coolify, Dokploy hay Komodo.

Bản thân "một Control Plane để deploy ứng dụng lên nhiều VPS" không phải là điểm khác biệt: Coolify và Dokploy đã có, quản lý server qua SSH.

## 19.1. Các điểm khác biệt

1. **Agent chỉ kết nối outbound.** Server sau NAT hoặc firewall chặt vẫn quản lý được mà không cần mở SSH hay bất kỳ port inbound nào tới Control Plane. Agent xác thực bằng chứng chỉ mTLS ngắn hạn.
2. **Release kiểm chứng được trên các VPS độc lập.** Mọi release đều bất biến và được pin bằng image digest. Rollout theo dõi riêng từng target và lần lượt đi qua các VPS độc lập mà không cần Docker Swarm.
3. **Chính sách deployment thực thi được.** Các tùy chọn container nguy hiểm bị cả Control Plane lẫn Agent từ chối, nên Control Plane bị chiếm quyền không thể âm thầm deploy container privileged.
4. **Tốn ít tài nguyên.** Toàn bộ Control Plane chạy trên 1 vCPU / 1 GB RAM (mục 2.2).
5. **Phân quyền và audit có sẵn trong bản mã nguồn mở.** RBAC, phân quyền theo resource và audit log không bị giữ lại cho bản trả phí.

MVP phải chứng minh được các điểm khác biệt 1–3 (mục 17).

## 19.2. Bức tranh cạnh tranh (tính đến tháng 11/2026)

| Sản phẩm | Phần trùng lặp | Khác biệt so với Unified Server |
|---|---|---|
| Coolify | PaaS tự host, nhiều server, deploy từ Git, rollback | Quản lý server qua SSH; tối thiểu theo tài liệu là 2 CPU / 2 GB RAM |
| Dokploy | PaaS tự host, server từ xa, build server, Traefik | Quản lý server từ xa qua SSH; vai trò tùy chỉnh và audit log là tính năng Enterprise |
| Komodo | Build và deploy trên nhiều server | Dùng agent riêng (Periphery). Cần kiểm tra hướng kết nối của nó trước khi khẳng định điểm khác biệt 1 so với Komodo |
| Kamal | Deploy Docker nhiều server với proxy zero-downtime | Chỉ có CLI, dựa trên SSH, không có dashboard |
| Termix | Quản lý server, SSH, Docker qua SSH | Công cụ vận hành server, không phải nền tảng deploy ứng dụng |
| Portainer | Quản lý Docker và Compose | Tập trung vào quản lý container thay vì build và release ứng dụng từ mã nguồn |

## 19.3. Ưu tiên sản phẩm

1. Trải nghiệm deploy multi-VPS xuất sắc.
2. Deploy Dockerfile và Compose đáng tin cậy.
3. Quản lý environment và secret đơn giản.
4. Lịch sử release và rollback rõ ràng.
5. Vận hành ứng dụng nhất quán.
6. Kết nối Agent outbound an toàn, với SSH không cần agent làm phương án dự phòng.
7. Tốn ít tài nguyên hạ tầng.

Sản phẩm nên tối ưu cho developer muốn sự tiện lợi của PaaS nhưng vẫn giữ quyền kiểm soát hạ tầng VPS của mình.

---

# 20. Cột mốc sản phẩm đầu tiên

Sản phẩm demo được đầu tiên cần hỗ trợ:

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

Mục tiêu đầu tiên không phải là xây một nền tảng DevOps hoàn chỉnh.

Mục tiêu đầu tiên là làm cho luồng công việc này đáng tin cậy, an toàn, quan sát được và dễ dùng.

**Unified Server: Deploy và vận hành ứng dụng trên hạ tầng VPS của bạn — không cần tự quản lý SSH và Docker.**

---

# Phụ lục A. Ghi chú phiên bản

## v3.3 (2026-11-29)

- Mục 16: thêm Phase 1.5 — Network & Ingress. Traefik, domain tùy chỉnh và HTTP-01 chuyển từ Phase 1 sang Phase 1.5; tiêu chí "online tại domain có HTTPS" và "chỉ mở 80/443" chuyển theo. Phase 0–3 (gồm 1.5) vẫn là MVP.
- Phase 1.5 thêm: network do Agent quản lý theo environment, chặn publish host port, Agent tự cài Traefik ("Serve domains"). Thiết kế chi tiết trong `docs/architecture/phase-1-5-network.md`.

## v3.2 (2026-11-25)

- Mục 12: thêm sơ đồ các lớp bảo mật và năm nguyên tắc không thể thương lượng.
- Nguyên tắc 2 (CA tách biệt khỏi Control Plane): thêm process Certificate Signer mới (3.2); CA key chỉ được mount vào `unified-signer`, không bao giờ vào container API hay database (7.2, 12.10, 15.1). Trước đây CA key được mount vào container Control Plane.
- Nguyên tắc 5 (binary Agent có chữ ký): chữ ký Ed25519 từ release pipeline được installer xác minh trong MVP, thay cho checksum SHA-256 do Control Plane phục vụ; `--rollback` trong MVP, rollback tự động kèm tự cập nhật ở P1 (12.4, 15.3, 6.16).
- Nguyên tắc 4 (operation chịu sự quản lý của chính sách): thêm mục 12.11, Phân quyền operation, với các bước kiểm tra theo thứ tự và mô hình chính sách theo loại operation, environment và server qua MVP, P1 và P2.
- Nguyên tắc 1 (không có remote shell): container exec mặc định tắt và chỉ trong container; lệnh pre-deploy chỉ chạy bên trong image của ứng dụng (6.9, 8.10).
- Nguyên tắc 3: chứng chỉ Agent gắn với server ID (`urn:unified-server:server:<id>`) (7.2).
- Đặt tên Agent Gateway và thêm giới hạn tốc độ (7.1). Threat model: cập nhật mục Control Plane bị chiếm quyền; thêm mục binary Agent độc hại.

## v3.1 (2026-11-25)

- Mục 12: thêm thứ tự ưu tiên bảo mật và tuyên bố rằng không kiến trúc nào an toàn tuyệt đối.
- Threat model: thêm process Agent bị chiếm quyền và chứng chỉ Agent hết hạn.
- Mục 12.4: thêm cô lập đặc quyền của Agent (Control Plane bị chiếm quyền so với Agent bị chiếm quyền; service user không phải root, systemd sandboxing, quyền thư mục state).
- Mục 12.6: cảnh báo đặc quyền Docker là bắt buộc trong tài liệu cài đặt và trên màn hình "Add server".
- Gia hạn và thu hồi chứng chỉ thuộc MVP. Phase 1 nay bao gồm cả server inventory, allowlist operation từ bản Agent đầu tiên, cài đặt có sandbox và audit event của Agent.
- Cấu trúc repository (mục 14): `encryption/` thay cho `secrets/`; thêm `platform/`, `store/` và `deployments/agent/`.
- Mô hình cài đặt Agent: binary native do systemd giám sát, với bố cục file, luồng cài đặt, unit file, nâng cấp, gỡ cài đặt và phát triển cục bộ (mục 15.3). Script cài đặt và binary do Control Plane phục vụ (mục 6.16).

## v3 (2026-11-25)

- Kết nối trong MVP chỉ dùng Agent. Chế độ SSH không cần agent chuyển sang P1 và được ghi rõ là có mức bảo đảm thấp hơn.
- Thống nhất ưu tiên, roadmap và Definition of Done: P0 = Phase 0–3 = MVP. Security baseline chuyển sang Phase 0; Domain & SSL và Release Management chuyển lên P0.
- Tổ chức lại roadmap thành các lát cắt dọc theo mục 20.
- Thêm quy tắc multi-VPS, đồng thời trong deployment, chiến lược zero-downtime START_FIRST, lệnh pre-deploy và rollback tự động (mục 8.4 và 8.8–8.11).
- Quy tắc build: builder server, Git credential ngắn hạn, registry đi kèm, credential pull theo từng operation. Compose `build:` hoãn sang P1.
- Domain & SSL: Traefik file provider (không dùng Docker socket), quy ước proxy network, HTTP-01 so với DNS-01, không cân bằng tải giữa các VPS trong MVP.
- PKI của Agent, listener Agent riêng với TLS passthrough, Agent tự thực thi chính sách, bảng đối chiếu mối đe dọa và biện pháp giảm thiểu, quản lý key và khôi phục.
- Schema: thêm release_images, role_bindings, user_sessions, api_tokens, agent_registration_tokens và registries; thêm cột cho host key, builder, kind của biến và trigger type; River thay cho bảng jobs tự viết; unique index cho deployment đang hoạt động.
- API: setup, session, domain, registry, thành viên và role binding, audit event, API token và endpoint Agent; một dạng request deployment duy nhất.
- Thêm các mục tiêu phi chức năng (mục 2.2) và viết lại phần điểm khác biệt của sản phẩm (mục 19).
