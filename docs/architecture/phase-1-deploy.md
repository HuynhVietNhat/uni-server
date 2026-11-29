# Phase 1 (phần còn lại): Deployment đầu tiên (kế hoạch)

> Trạng thái: **kế hoạch, chưa triển khai.** Nửa server và Agent của Phase 1 đã xong, xem [phase-0-1.md](phase-0-1.md). Tài liệu này thiết kế nửa còn lại theo [spec.md](../../spec.md) mục 16 và mục 20.

Mục tiêu: **một ứng dụng Node.js từ GitHub được build và deploy lên một VPS do Agent quản lý, qua health check.** Domain, HTTPS và network nằm trong phase riêng: [Phase 1.5 — Network & Ingress](phase-1-5-network.md).

```mermaid
flowchart LR
    GH["GitHub repo"] --> B["Build<br/>BuildKit trên<br/>VPS builder"]
    B --> R["Registry<br/>đi kèm"]
    R --> REL["Release<br/>bất biến<br/>(image digest)"]
    REL --> D["Deploy<br/>service.deploy"]
    D --> H["Health check"]
    H --> ON(["Ứng dụng chạy, healthy"])
    ON -.-> T["Phase 1.5:<br/>network, Traefik,<br/>domain + HTTPS"]
```

---

## 1. Hiện trạng và phạm vi

| Hạng mục Phase 1 | Trạng thái |
|---|---|
| Server inventory, Agent, PKI, Gateway, phân quyền operation, install.sh có chữ ký, audit | **đã xong** |
| Phát hiện Docker runtime | **đã xong** (`docker.info`) |
| River job queue (Phase 0 còn thiếu) | chưa làm |
| Application + environment + biến/secret | chưa làm |
| Tích hợp GitHub | chưa làm |
| Build bằng BuildKit trên VPS builder, registry đi kèm | chưa làm |
| Deployment job, protocol operation, state machine, log deployment | chưa làm |
| Traefik (file provider), domain riêng, chứng chỉ HTTP-01 | chuyển sang [Phase 1.5](phase-1-5-network.md) |
| Health check | chưa làm |

Ngoài phạm vi (đã có trong [phase-2.md](phase-2.md)): nhiều target, ROLLING, START_FIRST, Compose, webhook auto-deploy, DNS-01, lệnh pre-deploy. Phase 1 chỉ dùng **RECREATE trên một target**. Domain, Traefik và network do Agent quản lý nằm ở [Phase 1.5](phase-1-5-network.md).

---

## 2. Chia thành hai lát cắt

Làm tuần tự cả phase thì rất lâu mới thấy kết quả. Chia thành hai lát cắt, mỗi lát demo được. Phase 1.5 (network) làm được ngay sau lát A, song song với lát B:

```mermaid
flowchart LR
    subgraph A["Lát A: Deploy image có sẵn"]
        A1[River] --> A2[Application IMAGE<br/>+ environment + secret]
        A2 --> A3[Deployment engine<br/>RECREATE, 1 target]
        A3 --> A4[Agent: image.pull<br/>service.deploy/retire<br/>health_check]
    end
    subgraph B["Lát B: Từ mã nguồn"]
        B1[GitHub App] --> B2[Builder + BuildKit]
        B2 --> B3[Registry đi kèm]
        B3 --> B4[Release từ build]
    end
    N["Phase 1.5<br/>Network & Ingress"]
    A --> B
    A --> N
```

| Lát | Demo được | Ví dụ |
|---|---|---|
| A | Bấm Deploy → container chạy trên VPS, có log và health | `traefik/whoami`, `nginx` |
| B | Push lên GitHub → build → deploy (bấm tay; webhook ở Phase 2) | ứng dụng Node.js mẫu |

**Network trong Phase 1:** container được gắn tạm vào Docker default bridge, không publish host port, không có domain. Health check chạy từ Agent vào IP container. Phase 1.5 thay bằng network do Agent quản lý (`us-<app>-<env>`) và thêm Traefik.

---

## 3. Lát A: Deploy image có sẵn

### 3.1. Mô hình dữ liệu

Các bảng `applications`, `environments`, `environment_variables`, `deployment_targets`, `releases`, `release_images`, `deployments`, `deployment_targets_execution`, `deployment_logs`, `runtime_services` đã có trong migration 000001. Cần bổ sung (migration mới):

| Thay đổi | Lý do |
|---|---|
| `applications.image_repository TEXT` | Nguồn `IMAGE` cần biết image gốc (ví dụ `ghcr.io/acme/api`) |
| `applications.container_port INTEGER` | Port bên trong container để health check và Traefik đi tới |
| `applications.health_check JSONB` | `{type: HTTP\|TCP\|DOCKER, path, interval, timeout, retries, start_period}` (spec 11.4) |
| `applications.resources JSONB` | Giới hạn CPU/RAM (spec 8.1) |
| `environment_variables.kind` đã có; thêm `CHECK` cho `RUNTIME/BUILD_ARG/BUILD_SECRET` | Spec 9.2 |

```mermaid
erDiagram
    projects ||--o{ applications : has
    applications ||--o{ environments : has
    environments ||--o{ environment_variables : has
    environments ||--o{ deployment_targets : "deploy tới"
    servers ||--o{ deployment_targets : ""
    applications ||--o{ releases : ""
    releases ||--o{ release_images : "digest mỗi service"
    environments ||--o{ deployments : ""
    releases ||--o{ deployments : ""
    deployments ||--o{ deployment_targets_execution : "theo target"
    deployments ||--o{ deployment_logs : ""
    environments ||--o{ runtime_services : "đang chạy"
```

### 3.2. Biến môi trường và secret

- Mọi giá trị được mã hóa bằng [keyring.go](../../apps/api/internal/encryption/keyring.go) (envelope encryption đã có).
- `GET /environments/:id/variables` trả `value` cho biến thường và `"••••••"` cho biến `is_secret`. Không có API nào trả plaintext của secret.
- `PUT /environments/:id/variables` là upsert theo lô, trong một transaction, kèm audit `environment.variables.updated` (chỉ ghi **tên** biến, không ghi giá trị).
- Secret chỉ được giải mã trong worker, ngay trước khi gửi xuống Agent, và **chỉ cho Agent của target đó**.
- Agent truyền biến vào Docker qua `Env` của container create. Không ghi xuống đĩa và không log.
- Biến `BUILD_ARG` không được là secret (spec 9.2). Kiểm tra ở API.

### 3.3. River job queue

- Thêm River với migration riêng của River (spec 5.7: không tự tạo bảng jobs).
- `worker` (đã có process `cmd/worker`) chạy các River worker. API chỉ enqueue job.
- Enqueue **trong cùng transaction** với việc tạo deployment (`InsertTx`): không bao giờ có deployment mà không có job, hoặc ngược lại.

| Job | Việc làm | Retry |
|---|---|---|
| `deployment.run` | Chạy toàn bộ một deployment | Không tự retry cả job; từng bước có retry riêng |
| `deployment.reconcile` | Hỏi lại Agent khi operation timeout hoặc Agent kết nối lại | Có, backoff |
| `deployment_logs.cleanup` | Xóa log quá 30 ngày (spec 2.2) | Định kỳ mỗi ngày |

### 3.4. Luồng deploy (RECREATE, một target)

```mermaid
sequenceDiagram
    actor U as Developer
    participant API as API
    participant DB as PostgreSQL
    participant W as Worker (River)
    participant AG as Agent
    participant D as Docker

    U->>API: POST /environments/:id/deployments {release_id | image tag}
    API->>API: iam deployment.create · cấu hình hợp lệ?
    API->>DB: Transaction: resolve tag → digest, tạo release (nếu mới),<br/>tạo deployment PENDING, audit, enqueue job
    API-->>U: 201 {deployment}

    W->>DB: PENDING → PREPARING_TARGETS<br/>(unique index chặn deployment thứ hai)
    W->>DB: Giải mã biến của environment
    W->>AG: image.pull {repository@digest, registry_auth}
    AG->>D: POST /images/create (X-Registry-Auth, không ghi đĩa)
    W->>DB: DEPLOYING
    W->>AG: service.deploy {container spec, env, labels, resources}
    AG->>AG: policy.yaml: privileged? host network? mount?
    AG->>D: stop + remove container cũ (RECREATE)
    AG->>D: create + start container mới
    W->>DB: HEALTH_CHECKING
    W->>AG: deployment.health_check {type, path, port, timeout}
    AG->>D: đợi start_period, thử theo interval/retries
    alt healthy
        AG-->>W: healthy
        W->>DB: SUCCEEDED, ghi runtime_services, audit
    else unhealthy
        AG-->>W: unhealthy + 100 dòng log cuối của container
        W->>DB: FAILED, error_message, log
    end
```

Quy tắc:

- Deployment **không được** đánh dấu thành công chỉ vì Docker đã tạo container (spec 8.6). Phải qua health check. Nếu ứng dụng không cấu hình health check, dùng mặc định là "container vẫn running sau 10 giây".
- Mọi bước gửi xuống Agent có `operation_id` và `idempotency_key` cố định theo `(deployment, target, bước)`, nên retry một bước không bao giờ chạy hai lần.
- Agent mất kết nối giữa chừng: bước đó chuyển UNKNOWN, `deployment.reconcile` hỏi lại khi Agent quay lại. Timeout tổng (mặc định 30 phút) → TIMED_OUT.
- Log deployment ghi vào `deployment_logs` với `sequence_number` tăng dần, có che secret trước khi ghi.

### 3.5. Operation mới trên Agent

| Operation | Payload chính | Agent kiểm tra |
|---|---|---|
| `image.pull` | `image` (bắt buộc có `@sha256:`), `registry_auth` | chỉ chấp nhận digest |
| `service.deploy` | `name`, `image`, `env`, `labels`, `network`, `port`, `resources`, `restart_policy` | `policy.yaml`; tên container phải có tiền tố `us-`; không có host port trừ khi policy cho phép |
| `service.retire` | `labels` để tìm container | chỉ xóa container có label `unified-server.*`; không xóa volume |
| `deployment.health_check` | `type`, `path`, `port`, `interval`, `timeout`, `retries`, `start_period` | health check HTTP/TCP chạy **từ Agent** vào IP container trên Docker network |

Cùng với các operation này phải làm **ops store bền vững** trên Agent (`/var/lib/unified-agent/ops/`): lưu `operation_id → kết quả` để operation thay đổi state không bao giờ chạy hai lần (spec 7.6). Hiện tại Agent chỉ khử trùng lặp trong RAM.

Label gắn lên mọi container do Unified Server tạo:

```text
unified-server.managed=true
unified-server.application=<application_id>
unified-server.environment=<environment_id>
unified-server.release=<release_id>
unified-server.deployment=<deployment_id>
unified-server.service=<service_name>
```

### 3.6. API và UI

API (spec 6.4, 6.6, 6.8):

- `POST /projects/:id/applications`, `GET/PATCH/DELETE /applications/:id`
- `GET/POST /applications/:id/environments`, `PATCH/DELETE /environments/:id`
- `GET/PUT/DELETE /environments/:id/variables[/:key]`
- `POST/DELETE /environments/:id/targets`
- `POST /environments/:id/deployments`, `GET /deployments[/:id]`, `GET /deployments/:id/logs`, `POST /deployments/:id/cancel`

Quyền mới trong `iam`: `application.create/update/delete` (Owner, Admin), `environment.update` (Owner, Admin, Developer), `variables.update` (Owner, Admin, Developer), `deployment.create` (Owner, Admin, Developer), `deployment.view` (tất cả), `deployment.cancel` (Owner, Admin, Developer).

UI:

- Trang project → danh sách application → **New application** (wizard: nguồn → image/repo → port → health check).
- Trang application: tab Overview, Environments, Deployments.
- Environment: target, biến môi trường (ẩn/hiện secret khi nhập, không bao giờ hiện lại sau khi lưu).
- Trang deployment: các bước của state machine, log (polling trước; stream ở Phase 3), lỗi, nút Cancel.

---

## 4. Lát B: GitHub, build và registry

### 4.1. Tích hợp GitHub

Đề xuất dùng **GitHub App** thay vì personal access token:

| | GitHub App | Personal access token |
|---|---|---|
| Phạm vi | chỉ các repo được cài | mọi repo của user |
| Credential cho builder | installation token 1 giờ, chỉ đọc, đúng repo (spec 8.2) | token dài hạn → không được gửi tới builder |
| Webhook | cấu hình sẵn trong App | phải tạo từng repo |

- Private key của GitHub App được mã hóa bằng keyring, chỉ worker giải mã khi cần xin installation token.
- `POST /repositories` liên kết repo; `POST /repositories/:id/test` thử clone `ls-remote`.
- Webhook (`/webhooks/git/github`) được thiết kế trong [phase-2.md](phase-2.md) mục 3.6. Phase 1 chỉ cần deploy bằng tay một commit/branch.

### 4.2. Build trên VPS builder

```mermaid
sequenceDiagram
    participant W as Worker
    participant GH as GitHub
    participant AG as Agent (builder)
    participant BK as BuildKit
    participant REG as Registry đi kèm

    W->>GH: Xin installation token (1 giờ, contents:read, đúng repo)
    W->>AG: build.execute {repo, commit, dockerfile, context,<br/>git_token, build_args, build_secrets, push_to, registry_auth}
    AG->>AG: git clone --depth 1 @commit vào thư mục tạm
    AG->>BK: build (giới hạn CPU/RAM, timeout 30 phút)<br/>secret qua --secret, không qua build-arg
    BK-->>AG: log build (stream)
    AG->>REG: push image
    REG-->>AG: digest sha256:…
    AG->>AG: xóa thư mục tạm, quên git_token
    AG-->>W: SUCCEEDED {digest}
    W->>W: tạo release (image@digest) → deploy
```

- Chỉ server có `can_build = true` nhận `build.execute`. Server đang chạy Production cần opt-in riêng và có cảnh báo trên dashboard (spec 8.2).
- BuildKit chạy dưới dạng container `moby/buildkit` (rootless nếu được) do Agent quản lý, có giới hạn CPU/RAM.
- **Secret runtime của Production không bao giờ được gửi tới builder.** Chỉ biến `BUILD_ARG` và `BUILD_SECRET` được gửi.
- Build **không bao giờ chạy trên host Control Plane** (spec 1.4).
- Log build được lưu như log deployment (`builds.build_logs_reference` trỏ tới vị trí lưu).
- Tag image: `<commit-sha>`, `v<release>`; release luôn tham chiếu **digest** (spec 8.3).

### 4.3. Registry đi kèm

- Service `unified-registry` (CNCF Distribution) trong Compose của Control Plane, đặt sau Traefik của Control Plane trên cùng endpoint HTTPS.
- Xác thực bằng token ngắn hạn do API cấp theo từng operation: builder nhận quyền **push** đúng repository, target nhận quyền **pull** đúng repository. Agent không bao giờ ghi credential registry xuống đĩa (spec 8.3).
- Garbage collection định kỳ: giữ các digest được release tham chiếu, xóa phần còn lại sau 30 ngày.

---

## 5. Thứ tự triển khai

```mermaid
flowchart TB
    subgraph A["Lát A"]
        direction LR
        A1["1. River<br/>+ worker"] --> A2["2. Application/Environment<br/>CRUD + biến/secret"]
        A2 --> A3["3. Ops store<br/>trên Agent"]
        A3 --> A4["4. image.pull<br/>service.deploy/retire"]
        A4 --> A5["5. health_check<br/>+ deployment engine"]
        A5 --> A6["6. UI deploy<br/>+ log"]
    end
    subgraph B["Lát B"]
        direction LR
        B1["7. GitHub App"] --> B2["8. build.execute<br/>+ BuildKit"]
        B2 --> B3["9. Registry đi kèm"]
    end
    N["Phase 1.5: Network & Ingress<br/>(song song với lát B)"]
    A --> B
    A --> N
```

---

## 6. Tiêu chí nghiệm thu (spec mục 16)

| Tiêu chí | Cách kiểm thử | Lát |
|---|---|---|
| Ứng dụng Node.js từ GitHub được build và deploy lên một VPS do Agent quản lý, health check qua | Ứng dụng mẫu `deployments/examples/node-hello` trên VPS "Nhat Quant" | B |
| Agent không mở port nào; container ứng dụng không publish host port | `ss -tlnp` trên VPS | A |
| Log build và deployment hiển thị live | Xem trang deployment khi build (polling ở Phase 1, stream ở Phase 3) | A, B |
| Health check thất bại → deployment FAILED | Image có `/health` trả 500 | A |
| Agent từ chối loại operation không có trong allowlist | **đã kiểm thử** | — |
| Chứng chỉ Agent tự gia hạn | **đã kiểm thử** (`UNIFIED_AGENT_CERT_TTL=10m`) | — |
| Agent đã bị thu hồi không kết nối lại được | **đã kiểm thử** | — |
| Installer từ chối binary có chữ ký không hợp lệ | **đã kiểm thử** | — |
| Container API không truy cập được CA private key | **đã có**: CA key chỉ mount vào `signer` (kiểm tra lại bằng `docker compose exec api ls /run/secrets`) | — |

Test bổ sung:

- Hai lần bấm Deploy cùng lúc cho một environment: lần hai bị chặn (unique index) hoặc vào hàng đợi.
- `service.deploy` với `privileged: true` gửi thẳng qua hub (bỏ qua `Operator.Run`): Agent từ chối.
- Secret không xuất hiện trong `deployment_logs`, log của API, worker hay Agent (grep giá trị secret trong toàn bộ log sau một lần deploy).
- Builder không nhận được biến `RUNTIME` nào của environment Production.

---

## 7. Rủi ro và câu hỏi còn mở

| Vấn đề | Đề xuất |
|---|---|
| Health check HTTP từ Agent cần đi vào Docker network | Agent dùng IP container trên network của app; systemd đã cho `AF_INET` |
| BuildKit cần đặc quyền | Chạy `moby/buildkit:rootless` nếu kernel hỗ trợ; nếu không thì cần opt-in privileged cho riêng container BuildKit trong `policy.yaml` của builder |
| Registry đi kèm làm tăng tài nguyên Control Plane | Tùy chọn; ước tính ~30 MB RAM, vẫn trong ngân sách 1 GB (spec 2.2) |
| Dung lượng log build | Giới hạn 10 MB mỗi build, cắt phần giữa; chuyển sang object storage về sau (spec 5.5) |
| Image public không có digest khi user nhập tag | API resolve tag → digest lúc tạo deployment, lưu digest vào release |
