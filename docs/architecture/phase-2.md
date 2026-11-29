# Phase 2: Multi-VPS, Compose và zero-downtime (kế hoạch)

> Trạng thái: **kế hoạch, chưa triển khai.** Tài liệu này thiết kế Phase 2 theo [spec.md](../../spec.md) mục 16, dựa trên phần đã xây ở [phase-0-1.md](phase-0-1.md).

Mục tiêu của Phase 2: deploy một ứng dụng lên **nhiều VPS cùng lúc**, deploy **ứng dụng Docker Compose**, và deploy lại **không downtime** trên một VPS.

---

## 1. Điều kiện tiên quyết

Phase 2 xây trên deployment engine của Phase 1. Những phần sau phải xong trước:

| Phần của Phase 1 | Trạng thái | Phase 2 cần nó để |
|---|---|---|
| River job queue | chưa làm | chạy rollout nhiều bước, retry, hủy |
| Application + environment + biến/secret | chưa làm | cấu hình target, chiến lược, lệnh pre-deploy |
| Deployment engine (state machine, log) | chưa làm | mở rộng sang nhiều target |
| `image.pull`, `service.deploy`, `service.retire`, `deployment.health_check` trên Agent | đã có tên trong allowlist, chưa có code | ROLLING và START_FIRST ghép từ các operation này |
| Lưu operation ID trên Agent (mục 7.6) | chưa làm | operation thay đổi state không được chạy hai lần |
| Phase 1.5: network do Agent quản lý, Traefik, `proxy.apply_routes`, HTTP-01 ([phase-1-5-network.md](phase-1-5-network.md)) | chưa làm | START_FIRST chuyển traffic qua Traefik; DNS-01 mở rộng phần này |
| GitHub integration + build | chưa làm | auto-deploy qua webhook |

Thiết kế chi tiết của các phần này nằm trong [phase-1-deploy.md](phase-1-deploy.md). Thứ tự đề xuất: hoàn thành Phase 1 bằng luồng deploy image có sẵn (`source_type = IMAGE`), sau đó thêm GitHub và build, rồi mới vào Phase 2.

---

## 2. Tổng quan

```mermaid
flowchart TB
    TRIG["Trigger<br/>UI · API · Git webhook"] --> LOCK{"Environment đang có<br/>deployment chạy?"}
    LOCK -- có --> Q["QUEUED<br/>(webhook cũ đang chờ bị thay thế)"]
    LOCK -- không --> PLAN
    Q --> PLAN["Lập kế hoạch rollout<br/>loại app × số target × strategy"]

    PLAN --> DF{"Loại ứng dụng"}
    DF -- Dockerfile/Image --> NT{"Số target"}
    DF -- Compose --> CMP["Compose<br/>đúng 1 target<br/>RECREATE"]

    NT -- 1 --> SF["START_FIRST<br/>(hoặc RECREATE)"]
    NT -- "≥ 2" --> RO["ROLLING<br/>từng target một"]

    SF --> PRE
    RO --> PRE
    CMP --> PRE["RUNNING_PRE_DEPLOY<br/>(target đầu tiên)"]
    PRE --> DEP["DEPLOYING → HEALTH_CHECKING<br/>theo dõi từng target"]
    DEP --> END{"Kết quả"}
    END --> S[SUCCEEDED]
    END --> P[PARTIALLY_SUCCEEDED]
    END --> F[FAILED → ROLLING_BACK?]
```

Các hạng mục, theo spec mục 16:

| # | Hạng mục | Spec |
|---|---|---|
| 2.1 | Nhiều deployment target, chiến lược ROLLING | 8.4, 8.8 |
| 2.2 | Chiến lược START_FIRST (zero-downtime trên một VPS) | 8.4 |
| 2.3 | Ứng dụng Compose trên một target, có kiểm tra policy | 8.1, 12.6 |
| 2.4 | Trạng thái theo từng target, PARTIALLY_SUCCEEDED | 8.5, 8.8 |
| 2.5 | Khóa deployment theo environment, thay thế webhook đang chờ | 8.9 |
| 2.6 | Auto-deploy qua Git webhook | 6.5, 8.9 |
| 2.7 | Chứng chỉ DNS-01 cho domain nhiều target | 10 |
| 2.8 | Lệnh pre-deploy | 8.10 |

---

## 3. Thiết kế chi tiết

### 3.1. Chọn chiến lược

| Ứng dụng | Target | Có health check | Có host port / volume | Chiến lược mặc định | Cho phép ghi đè |
|---|---|---|---|---|---|
| Dockerfile/Image | 1 | có | không | START_FIRST | RECREATE |
| Dockerfile/Image | 1 | không, hoặc có host port/volume | — | RECREATE | — |
| Dockerfile/Image | ≥ 2 | — | phải stateless (không volume) | ROLLING | — |
| Compose | đúng 1 | — | — | RECREATE | — |

Quy tắc kiểm tra **trước khi tạo job** (spec 6.8: "Validate configuration and permissions before creating jobs"):

- Compose có hơn một target → 422 `COMPOSE_SINGLE_TARGET`.
- Ứng dụng nhiều target có named volume hoặc bind mount → 422 `MULTI_TARGET_REQUIRES_STATELESS`.
- Request ghi đè `strategy` bằng một chiến lược không hợp lệ cho loại ứng dụng → 422 `STRATEGY_NOT_ALLOWED`.

### 3.2. ROLLING (nhiều VPS)

Mỗi target được cập nhật lần lượt theo `deployment_order`. Ở từng target, dùng START_FIRST nếu được, nếu không thì RECREATE.

```mermaid
sequenceDiagram
    participant W as Worker (River)
    participant DB as PostgreSQL
    participant A1 as Agent VPS-1
    participant A2 as Agent VPS-2

    W->>DB: deployment DEPLOYING<br/>tạo deployment_targets_execution cho mỗi target
    W->>A1: container.run_one_off (pre-deploy, chỉ target đầu tiên)
    A1-->>W: exit 0
    W->>A1: image.pull + service.deploy
    W->>A1: deployment.health_check
    A1-->>W: healthy
    W->>DB: target VPS-1 SUCCEEDED

    W->>A2: image.pull + service.deploy
    W->>A2: deployment.health_check
    A2-->>W: unhealthy
    W->>DB: target VPS-2 FAILED → dừng rollout

    alt auto_rollback = true
        W->>DB: deployment ROLLING_BACK<br/>tạo deployment ROLLBACK (release trước) cho VPS-1
    else auto_rollback = false
        W->>DB: deployment PARTIALLY_SUCCEEDED
    end
```

Kết quả cuối của deployment nhiều target:

| Kết quả các target | Trạng thái deployment |
|---|---|
| Mọi target được bật đều thành công | SUCCEEDED |
| Có target lỗi, có target đã cập nhật, `auto_rollback = false` | PARTIALLY_SUCCEEDED |
| Có target lỗi, `auto_rollback = true` | ROLLING_BACK → ROLLED_BACK (hoặc FAILED nếu rollback lỗi) |
| Target đầu tiên đã lỗi | FAILED (không có gì để rollback) |
| Không có release thành công nào trước đó | FAILED, không rollback |

### 3.3. START_FIRST (zero-downtime trên một VPS)

```mermaid
sequenceDiagram
    participant W as Worker
    participant AG as Agent
    participant D as Docker
    participant T as Traefik

    Note over T: Đang trỏ tới container cũ (release N)
    W->>AG: service.deploy (release N+1, tên container mới)
    AG->>D: create + start container mới trên proxy network
    W->>AG: deployment.health_check (container mới)
    alt healthy
        W->>AG: proxy.apply_routes (trỏ sang container mới)
        AG->>T: ghi file cấu hình động (atomic rename)
        T-->>T: tự reload, request mới đi vào N+1
        W->>AG: service.retire (release N, đợi drain)
        AG->>D: stop (SIGTERM, grace period) + remove
    else unhealthy
        W->>AG: service.retire (release N+1)
        Note over T: Không đổi gì: N vẫn phục vụ traffic.<br/>Deployment FAILED, không cần rollback.
    end
```

Các điểm cần chú ý khi làm:

- **Tên container** gắn với release: `<app>-<env>-<service>-r<version>`, để cũ và mới chạy song song được.
- **Label** của container: `unified-server.application`, `.environment`, `.release`, `.deployment`. Agent dùng các label này để tìm container khi retire và khi đối soát (reconcile).
- **Không có host port**: container chỉ vào network ingress của environment (Phase 1.5), Traefik đi tới chúng theo tên. Nếu service publish host port thì không dùng được START_FIRST và phải chuyển về RECREATE.
- **Drain:** đợi một khoảng cấu hình được (mặc định 10 giây) sau khi đổi route rồi mới stop container cũ, để request đang chạy kịp xong.
- **Ghi cấu hình Traefik phải atomic:** ghi ra file tạm rồi `rename` vào đúng tên, để Traefik không bao giờ đọc phải file ghi dở.

### 3.4. Ứng dụng Compose và kiểm tra policy hai lớp

```mermaid
flowchart LR
    SRC["File Compose"] --> CP1

    subgraph CP["Control Plane"]
        CP1["Parse YAML<br/>(compose-go)"] --> CP2{"Policy:<br/>privileged? host network?<br/>pid/ipc host? docker.sock?<br/>bind mount ngoài allowlist?<br/>cap_add? devices? build:?"}
        CP2 -- vi phạm --> R1["422 COMPOSE_POLICY_VIOLATION<br/>kèm danh sách lỗi"]
        CP2 -- ok --> CP3["Nhúng secret, ghim image digest<br/>lưu compose_snapshot"]
    end

    CP3 --> AG1

    subgraph AG["Agent"]
        AG1["compose.validate<br/>parse lại"] --> AG2{"policy.yaml<br/>cục bộ"}
        AG2 -- vi phạm --> R2["FAILED: POLICY_VIOLATION"]
        AG2 -- ok --> AG3["compose.deploy<br/>docker compose up -d<br/>project = app-env"]
    end
```

- Policy của Control Plane và của Agent **dùng chung một bộ kiểm tra** đặt trong `packages/protocol` (hoặc một package `policy` dùng chung). Agent áp thêm `policy.yaml` cục bộ, file mà Control Plane không sửa được.
- `build:` trong Compose bị từ chối ở MVP (spec 1.4): mọi service phải dùng `image:`.
- Control Plane đổi tag thành **digest** trước khi gửi xuống, nên release bất biến.
- File Compose và `.env` được ghi vào `/var/lib/unified-agent/apps/<project>/`, với quyền 0600 cho `.env`. Secret không bao giờ nằm trong log.
- `compose.remove` không bao giờ xóa volume (không dùng `down -v`).
- **Agent cần `docker compose`**: hoặc gọi CLI plugin (đơn giản, cần thêm `ExecPaths` vào sandbox systemd), hoặc nhúng thư viện compose (binary to hơn). Đề xuất **gọi CLI**, vì install.sh đã kiểm tra có plugin Compose.

Kiểm thử nghiệm thu: tắt bước kiểm tra của Control Plane trong test, gửi thẳng `privileged: true` → Agent phải từ chối.

### 3.5. Khóa deployment và thay thế webhook đang chờ

```mermaid
stateDiagram-v2
    [*] --> PENDING
    PENDING --> QUEUED: environment đang bận
    PENDING --> BUILDING: environment rảnh
    QUEUED --> CANCELLED: bị thay thế bởi webhook mới hơn
    QUEUED --> BUILDING: deployment trước kết thúc
    BUILDING --> PUSHING_IMAGE
    PUSHING_IMAGE --> PREPARING_TARGETS
    PREPARING_TARGETS --> RUNNING_PRE_DEPLOY
    RUNNING_PRE_DEPLOY --> DEPLOYING
    RUNNING_PRE_DEPLOY --> FAILED: lệnh pre-deploy lỗi
    DEPLOYING --> HEALTH_CHECKING
    HEALTH_CHECKING --> SUCCEEDED
    HEALTH_CHECKING --> PARTIALLY_SUCCEEDED
    HEALTH_CHECKING --> FAILED
    HEALTH_CHECKING --> ROLLING_BACK
    ROLLING_BACK --> ROLLED_BACK
    ROLLING_BACK --> FAILED
    SUCCEEDED --> [*]
```

- **Khóa:** partial unique index `uq_deployments_active_per_environment` đã có trong migration 000001. Chuyển sang BUILDING là một `UPDATE`; nếu vi phạm unique thì deployment ở lại QUEUED. Database bảo đảm, không phụ thuộc vào code.
- **Hàng đợi:** khi một deployment kết thúc, worker lấy deployment QUEUED cũ nhất của cùng environment (`SELECT … FOR UPDATE SKIP LOCKED`).
- **Thay thế:** khi webhook tạo deployment mới, mọi deployment **QUEUED** do `GIT_WEBHOOK` kích hoạt của cùng environment chuyển sang CANCELLED, với lý do "superseded by <id>". Deployment đang chạy không bao giờ bị hủy tự động. Deployment kích hoạt bằng tay không bị thay thế.
- **Khử trùng lặp webhook:** `deployments.trigger_reference` lưu delivery ID. Cần thêm unique index `(environment_id, trigger_reference)` để GitHub gửi lại cũng không tạo deployment thứ hai.

### 3.6. Auto-deploy qua Git webhook

```mermaid
sequenceDiagram
    participant GH as GitHub
    participant API as API /webhooks/git/github
    participant DB as PostgreSQL
    participant W as Worker

    GH->>API: push (X-Hub-Signature-256, X-GitHub-Delivery)
    API->>API: Kiểm tra HMAC SHA-256 (so sánh constant-time)
    API->>DB: delivery ID đã thấy? → 200, bỏ qua
    API->>DB: Tìm environment có deployment_branch = branch<br/>và auto_deploy = true
    API->>DB: Transaction: hủy webhook QUEUED cũ,<br/>tạo deployment (trigger GIT_WEBHOOK), audit
    API-->>GH: 202 (không build đồng bộ)
    API->>W: enqueue job River
```

Webhook đi qua **cùng lớp phân quyền operation** (spec 12.11) với principal là "webhook của repository X". Lớp này chỉ cho deploy lên environment bật `auto_deploy`.

### 3.7. DNS-01 cho domain nhiều target

| Domain được phục vụ bởi | Challenge | Lý do |
|---|---|---|
| 1 target | HTTP-01 | đơn giản, không cần DNS API |
| ≥ 2 target | DNS-01 (Cloudflare trước) | với HTTP-01, Let's Encrypt có thể gọi tới một target khác target đã xin chứng chỉ |

- Cloudflare API token (quyền tối thiểu: `Zone.DNS:Edit` trên đúng zone) được lưu **mã hóa**, và chỉ gửi xuống Agent của các target phục vụ domain đó, theo từng operation `proxy.apply_routes`.
- Agent ghi token vào file môi trường của Traefik (0600), không ghi vào log.
- Mỗi target tự xin chứng chỉ riêng (spec 10). Cấp chứng chỉ tập trung để sau.
- UI cảnh báo: DNS round-robin không nhận biết health, VPS lỗi vẫn nhận traffic cho tới khi gỡ bản ghi DNS.

### 3.8. Lệnh pre-deploy

- Chạy **một lần** cho mỗi deployment, trên **target đầu tiên**, trong container dùng một lần (`container.run_one_off`) từ image của release mới, với biến môi trường runtime của environment.
- Chạy **trước** khi chuyển traffic. Exit code khác 0 hoặc timeout (mặc định 10 phút) → FAILED, traffic không đổi.
- Output được stream vào log deployment, có che secret.
- Lệnh chỉ đến từ cấu hình environment (`environments.pre_deploy_command`). Không có API chạy lệnh tùy ý.
- UI ghi rõ: lệnh phải chạy lại nhiều lần được an toàn, vì nền tảng không rollback tác động của nó (ví dụ migration).

---

## 4. Thay đổi cần làm

### 4.1. Database (migration 000004+)

Phần lớn bảng đã có trong migration 000001. Cần bổ sung:

| Thay đổi | Mục đích |
|---|---|
| `environments.auto_deploy BOOLEAN DEFAULT FALSE` | Webhook chỉ deploy khi bật (spec 12.11) |
| `environments.rollout_failure_policy VARCHAR(20) DEFAULT 'STOP'` | Chính sách khi một target lỗi |
| `environments.drain_seconds INTEGER DEFAULT 10` | Thời gian drain cho START_FIRST |
| `UNIQUE (environment_id, trigger_reference)` trên `deployments` | Khử trùng lặp webhook |
| Bảng `dns_providers` (provider, `encrypted_token`, `key_version`) | Credential cho DNS-01 |
| `domains.dns_provider_id` | Domain nào dùng provider nào |
| `deployment_targets_execution.phase` | Theo dõi bước của từng target (PULLING, STARTING, HEALTH_CHECKING, SWITCHING, RETIRING) |

### 4.2. Protocol (`packages/protocol`)

| Operation | Payload chính | Có thay đổi state |
|---|---|---|
| `compose.validate` | `compose_yaml` | không |
| `compose.deploy` | `project`, `compose_yaml`, `env` (secret), `registry_auth` | có |
| `compose.remove` | `project` (không bao giờ xóa volume) | có |
| `container.run_one_off` | `image`, `command`, `env`, `timeout` | có |
| `proxy.apply_routes` | `routes[]`, `challenge`, `dns_credentials` | có |

Mọi operation có thay đổi state đều cần `idempotency_key` và được Agent lưu kết quả lại (spec 7.6).

### 4.3. Agent

- `internal/compose`: ghi file, gọi `docker compose`, lấy trạng thái service.
- `internal/policy`: kiểm tra Compose đã parse dựa trên `policy.yaml` (các trường đã có sẵn: `allow_privileged`, `allowed_bind_mount_prefixes`…).
- `internal/proxy`: sinh cấu hình động của Traefik, ghi atomic, cấu hình resolver DNS-01.
- `internal/operations`: lưu lâu dài ID của các operation đã xong trong `/var/lib/unified-agent/ops/`.
- Unit systemd: cho phép chạy `docker compose` (`ExecPaths`), thêm `ReadWritePaths` cho thư mục app.

### 4.4. Control Plane

- `internal/deployment`: lập kế hoạch rollout, các bước ROLLING/START_FIRST/RECREATE, đồng hồ timeout, quyết định kết quả cuối.
- `internal/jobs`: các job River `deployment.run`, `deployment.dequeue_next`, `deployment.reconcile`.
- `internal/repository`: handler webhook GitHub, kiểm tra HMAC.
- `internal/domain`: chọn HTTP-01 hay DNS-01, quản lý DNS provider.
- Action mới trong `iam`: `deployment.create`, `deployment.cancel`, `environment.update`, `domain.manage`.

### 4.5. Dashboard

- Form environment: danh sách target (kéo để đổi thứ tự), chiến lược, auto-deploy, lệnh pre-deploy.
- Trang deployment: một cột tiến trình cho mỗi target, log lọc theo target, nút hủy và rollback.
- Editor Compose: hiển thị lỗi policy theo dòng.
- Domain: chọn DNS provider khi domain có nhiều target, kèm cảnh báo về DNS round-robin.

---

## 5. Thứ tự triển khai đề xuất

```mermaid
flowchart LR
    S1["1. Khóa + hàng đợi<br/>theo environment"] --> S2["2. Nhiều target<br/>+ ROLLING<br/>+ trạng thái theo target"]
    S2 --> S3["3. START_FIRST<br/>+ chuyển route Traefik"]
    S3 --> S4["4. Lệnh pre-deploy"]
    S4 --> S5["5. Compose<br/>+ policy hai lớp"]
    S5 --> S6["6. Webhook<br/>auto-deploy + thay thế"]
    S6 --> S7["7. DNS-01"]
```

Mỗi bước tự demo được. Bước 1–2 có thể làm ngay sau khi Phase 1 deploy được một target.

---

## 6. Tiêu chí nghiệm thu và cách kiểm thử

| Tiêu chí (spec mục 16) | Cách kiểm thử |
|---|---|
| Ba VPS được đăng ký bằng Agent, một VPS sau NAT không mở port inbound | VPS "Nhat Quant" + 2 VPS/VM nữa; trên VPS sau NAT, `ss -tlnp` không có port nào của Agent |
| Ứng dụng Dockerfile rollout lên hai VPS; target thứ hai lỗi thì dừng rollout | Release có health check luôn lỗi trên VPS-2 (biến môi trường); kiểm tra VPS-1 rollback, deployment ROLLED_BACK |
| Ứng dụng một VPS deploy lại không mất request | Chạy `hey` hoặc `k6` gửi request liên tục trong lúc deploy START_FIRST; yêu cầu 0 lỗi 5xx và 0 lỗi kết nối |
| Ứng dụng Compose nhiều service deploy lên một VPS | Ví dụ `web` + `worker` + `redis` trong `deployments/examples/` |
| `privileged: true` hoặc mount Docker socket bị Control Plane từ chối, và Agent cũng từ chối khi bỏ qua bước kiểm tra của Control Plane | Test tích hợp gửi `compose.deploy` thẳng qua hub, không qua `Operator.Run` |

Test bổ sung:

- Hai webhook liên tiếp cho cùng environment: webhook đầu đang chờ sẽ bị CANCELLED, chỉ webhook sau chạy.
- GitHub gửi lại cùng delivery ID: không tạo deployment thứ hai.
- Agent mất kết nối giữa lúc `service.deploy`: sau khi kết nối lại, worker gọi đối soát (`GetOperation`) thay vì coi là lỗi (spec 7.6).
- Lệnh pre-deploy exit 1: container cũ vẫn phục vụ, deployment FAILED.

---

## 7. Rủi ro và câu hỏi còn mở

| Vấn đề | Đề xuất |
|---|---|
| Agent cần `docker compose` CLI trong sandbox systemd | Cho phép bằng `ExecPaths`; kiểm tra phiên bản plugin lúc cài |
| START_FIRST với ứng dụng giữ kết nối lâu (WebSocket) | Drain cấu hình được; ghi tài liệu rằng kết nối lâu sẽ bị cắt khi retire |
| Rollback một phần khi VPS-1 đã chạy migration | Spec chấp nhận: migration phải chạy lại được an toàn; UI cảnh báo |
| Token DNS-01 được gửi tới nhiều VPS | Token quyền tối thiểu, chỉ gửi tới target của domain đó, xoay vòng được |
| Webhook từ repository chưa liên kết | Trả 404 sau khi kiểm tra chữ ký; không tiết lộ repository nào tồn tại |
