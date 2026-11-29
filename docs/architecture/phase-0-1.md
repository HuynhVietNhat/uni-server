# Phase 0 và Phase 1: Những gì đã xây dựng

Tài liệu này mô tả phần đã triển khai của Phase 0 (nền tảng) và Phase 1 (server và Agent), đối chiếu với [spec.md](../../spec.md). Các sơ đồ dùng Mermaid: GitHub hiển thị trực tiếp; trong VS Code cần extension "Markdown Preview Mermaid Support".

Phạm vi: Phase 0 đã xong, trừ River job queue và CI pipeline. Phase 1 mới xong phần server và Agent; phần GitHub, build, deploy, Traefik và domain chưa làm (xem [mục 5](#5-chưa-làm)).

---

## 1. Kiến trúc tổng thể

```mermaid
flowchart LR
    subgraph Browser
        UI[Dashboard React]
    end

    subgraph CP["Control Plane (Docker Compose)"]
        WEB["web<br/>nginx :3000"]
        API["api<br/>REST /api/v1<br/>Agent Gateway :8443"]
        SIGNER["signer<br/>giữ CA key<br/>network: none"]
        PG[(PostgreSQL)]
        WORKER[worker]
        DIST[/"bin/agent-dist<br/>binary + .sig"/]
    end

    subgraph VPS["VPS được quản lý"]
        AGENT["unified-agent<br/>systemd, user không phải root"]
        DOCKER[Docker Engine]
    end

    UI -->|HTTPS + cookie| WEB
    WEB -->|"/api/, /agent/"| API
    API --> PG
    WORKER --> PG
    API -->|"Unix socket<br/>ký CSR"| SIGNER
    API -.->|đọc| DIST
    AGENT ==>|"outbound mTLS<br/>WebSocket :8443"| API
    AGENT -->|"/var/run/docker.sock"| DOCKER
```

Điểm chính:

- **Agent luôn tự kết nối ra ngoài** (outbound) tới Control Plane. Control Plane không bao giờ kết nối vào VPS, và Agent không mở port nào. Vì vậy VPS sau NAT vẫn quản lý được.
- **CA key chỉ nằm trong container `signer`.** Container này không có mạng (`network_mode: none`) và chỉ nói chuyện với API qua một Unix socket trên volume dùng chung. API và database không bao giờ có CA key.
- **Có hai cổng vào:** `:3000` cho trình duyệt (nginx chuyển tiếp `/api/` và `/agent/` tới API), `:8443` cho Agent (API tự terminate mTLS).

| Service | Vai trò | Secret được mount |
|---|---|---|
| `postgres` | Database | mật khẩu DB |
| `signer` | Ký chứng chỉ client cho Agent | Agent CA cert + **CA key** |
| `api` | REST API, Agent Gateway, phục vụ install.sh và binary | master key, CA cert (không có key), gateway cert/key, release **public** key |
| `worker` | Job nền (chưa có job thật) | master key |
| `web` | Dashboard tĩnh + reverse proxy | — |
| `agent-dev` | Agent chạy trong container để dev local (profile `agent`) | — |

---

## 2. Phase 0: nền tảng

### 2.1. Đường đi của một request

```mermaid
flowchart TD
    REQ[Request từ trình duyệt] --> SESS{"Có cookie<br/>unified_session hợp lệ?"}
    SESS -- không --> R401[401 UNAUTHENTICATED]
    SESS -- có --> CSRF{"POST/PUT/PATCH/DELETE:<br/>X-CSRF-Token khớp<br/>cookie unified_csrf?"}
    CSRF -- không --> R403a[403 CSRF]
    CSRF -- có --> IAM{"iam.Can(role, action)?"}
    IAM -- không --> R403b[403 FORBIDDEN]
    IAM -- có --> SCOPE["Truy vấn luôn lọc theo<br/>organization_id"]
    SCOPE --> TX["Transaction:<br/>thay đổi dữ liệu + audit event"]
    TX --> RESP["Response {data, meta}<br/>hoặc {error: {code, message, details}}"]
```

- **Session:** token ngẫu nhiên nằm trong cookie HttpOnly `unified_session`; database chỉ lưu hash của token. Session có hạn và thu hồi được (bảng `user_sessions`).
- **CSRF:** double-submit token. Client gọi `GET /api/v1/auth/csrf`, giữ cookie `unified_csrf`, rồi gửi lại giá trị đó trong header `X-CSRF-Token`.
- **Phân quyền:** ma trận vai trò × action nằm trong [iam.go](../../apps/api/internal/iam/iam.go). Frontend dùng bản sao ([permissions.ts](../../apps/web/src/lib/permissions.ts)) chỉ để ẩn nút; backend mới là nơi kiểm tra thật.
- **Cô lập organization:** mọi truy vấn trên dữ liệu thuộc organization đều có điều kiện `organization_id`. Truy cập server của organization khác trả về 404, không phải 403, để không lộ việc server đó tồn tại.
- **Audit:** event được ghi trong **cùng transaction** với thay đổi. Thay đổi không thể thành công mà thiếu audit. Các khóa `token`, `password`, `secret` trong metadata bị che.

### 2.2. Setup lần đầu và đăng nhập

```mermaid
sequenceDiagram
    actor U as Administrator
    participant W as Dashboard
    participant A as API
    participant DB as PostgreSQL

    U->>W: Mở dashboard lần đầu
    W->>A: GET /setup
    A->>DB: Đã có user nào chưa?
    A-->>W: needs_setup = true
    U->>W: Nhập email, mật khẩu, tên organization
    W->>A: POST /setup
    A->>DB: Transaction: tạo organization + user (Argon2id) + OWNER + audit
    Note over A,DB: Chỉ chạy được khi chưa có user nào.<br/>Không có tài khoản mặc định.

    U->>W: Đăng nhập
    W->>A: POST /auth/login
    A->>A: Throttle: 5 lần / 15 phút theo email,<br/>20 lần / 15 phút theo IP
    A->>DB: So khớp hash Argon2id, tạo session
    A-->>W: Set-Cookie unified_session (HttpOnly)
```

### 2.3. Vai trò

| Action | Owner | Admin | Developer | Operator | Viewer |
|---|:-:|:-:|:-:|:-:|:-:|
| `project.view`, `server.view`, `server.runtime.view` | ✓ | ✓ | ✓ | ✓ | ✓ |
| `project.create/update/delete` | ✓ | ✓ | | | |
| `server.create/update/delete` | ✓ | ✓ | | | |
| `agent.install`, `agent.revoke` | ✓ | ✓ | | | |
| `container.logs.view` | ✓ | ✓ | ✓ | ✓ | |

Viewer không được xem log container vì log có thể chứa secret.

### 2.4. Mã hóa secret

[keyring.go](../../apps/api/internal/encryption/keyring.go) triển khai envelope encryption: mỗi giá trị được mã hóa bằng một data key riêng, data key được bọc bằng master key. Master key là một file mount từ host (`secrets/master.key`), không bao giờ nằm trong PostgreSQL. Key có phiên bản, nên xoay vòng master key chỉ cần bọc lại các data key.

---

## 3. Phase 1: server và Agent

### 3.1. Toàn bộ vòng đời

```mermaid
flowchart LR
    A["1. Add server<br/>(dashboard)"] --> B["2. Generate<br/>install command"]
    B --> C["3. Chạy install.sh<br/>trên VPS"]
    C --> D["4. Register<br/>token + CSR → cert"]
    D --> E["5. Connect<br/>WebSocket mTLS"]
    E --> F["6. Heartbeat 30s<br/>+ operation"]
    F --> G["7. Tự gia hạn cert<br/>ở 2/3 thời hạn"]
    G --> E
    F --> H["Revoke / Delete"]
```

### 3.2. Add server và tạo lệnh cài đặt

```mermaid
sequenceDiagram
    actor U as Admin
    participant W as Dashboard
    participant A as API
    participant DB as PostgreSQL

    U->>W: Servers → Add server (tên, hostname…)
    W->>A: POST /servers
    A->>DB: Tạo server (status PENDING) + audit server.created
    Note over A: Tên trùng → 422, fields.name

    U->>W: Generate install command
    W->>A: POST /servers/:id/install-agent
    A->>A: token = "usrt_" + base64url(32 byte ngẫu nhiên)
    A->>DB: Thu hồi token cũ chưa dùng,<br/>lưu SHA-256(token), hết hạn sau 1 giờ, + audit
    A-->>W: { command, expires_at }
    W-->>U: curl -fsSL …/agent/v1/install.sh | sudo UNIFIED_TOKEN=usrt_… sh<br/>+ cảnh báo: Agent có quyền tương đương root qua Docker
```

Token chỉ hiển thị một lần. Database chỉ giữ hash, nên lộ database cũng không dùng được token.

### 3.3. install.sh trên VPS

```mermaid
flowchart TD
    S([sudo sh install.sh]) --> CHK{"Kiểm tra:<br/>root? systemd?<br/>amd64/arm64?<br/>Docker 24+? openssl?"}
    CHK -- thiếu --> X1[Dừng, báo lỗi]
    CHK -- đủ --> USR["Tạo user unified-agent<br/>(không shell, không home)<br/>thêm vào nhóm docker"]
    USR --> DL["Tải binary + .sig<br/>từ /agent/v1/download/linux/ARCH"]
    DL --> PIN{"Đã có<br/>/etc/unified-agent/release.pub?"}
    PIN -- có --> KEY1[Dùng key đã pin]
    PIN -- chưa --> KEY2[Dùng key nhúng trong script, rồi pin lại]
    KEY1 --> VER
    KEY2 --> VER{"openssl pkeyutl -verify<br/>chữ ký Ed25519 hợp lệ?"}
    VER -- không --> X2[Dừng: binary bị sửa<br/>hoặc ký bằng key khác]
    VER -- có --> INST["Cài /usr/local/bin/unified-agent<br/>ghi agent.yaml, policy.yaml,<br/>unit systemd"]
    INST --> REG["runuser -u unified-agent --<br/>unified-agent register"]
    REG --> START["systemctl enable --now unified-agent"]
    START --> OK([Server chuyển ONLINE])
```

Các chế độ khác của cùng script:

| Lệnh | Tác dụng |
|---|---|
| `--upgrade` | Xác minh chữ ký bằng key **đã pin**, giữ binary cũ thành `unified-agent.previous`, thay binary, restart. Nếu service không lên thì tự rollback. Danh tính (key, cert) giữ nguyên. |
| `--rollback` | Khôi phục binary `unified-agent.previous`. |
| `--uninstall` | Dừng service, xóa unit, binary, config, state và user. **Không** thu hồi Agent: phải revoke thêm trên dashboard. |

Bố cục file trên VPS:

```text
/usr/local/bin/unified-agent          root:root 0755        binary
/etc/unified-agent/agent.yaml         root:unified-agent 0640  URL + fingerprint gateway
/etc/unified-agent/policy.yaml        root:root 0644        chính sách cục bộ (Agent chỉ đọc)
/etc/unified-agent/release.pub        root:root 0644        release public key đã pin
/var/lib/unified-agent/               unified-agent 0700    key (0600), cert, CA cert
```

### 3.4. Đăng ký (register)

```mermaid
sequenceDiagram
    participant AG as Agent (VPS)
    participant GW as Agent Gateway :8443
    participant DB as PostgreSQL
    participant SG as Signer

    AG->>AG: Tạo private key P-256 tại chỗ + CSR<br/>(key không bao giờ rời VPS)
    AG->>GW: POST /agent/v1/register<br/>{token, csr, host facts}<br/>TLS: pin SHA-256 fingerprint của gateway
    GW->>GW: Rate limit theo IP
    rect rgb(240, 240, 255)
    Note over GW,DB: Một transaction
    GW->>DB: Consume token: UPDATE … SET used_at<br/>WHERE hash khớp, chưa dùng, chưa hết hạn
    GW->>SG: Ký CSR cho server_id (Unix socket)
    SG->>SG: Rate limit, ghi log,<br/>cert 30 ngày, chỉ ClientAuth,<br/>URI SAN urn:unified-server:server:<id>
    SG-->>GW: certificate
    GW->>DB: Upsert agent (serial, hết hạn),<br/>lưu host facts, audit agent.registered
    end
    GW-->>AG: {certificate, ca_certificate, server_id}
    AG->>AG: Ghi cert vào state dir (ghi atomic)
```

Nếu bất kỳ bước nào lỗi, transaction rollback và token **không** bị tiêu thụ, nên có thể thử lại.

### 3.5. Kết nối, heartbeat và operation

```mermaid
sequenceDiagram
    participant AG as Agent
    participant GW as Agent Gateway
    participant DB as PostgreSQL
    actor U as User
    participant API as REST API

    AG->>GW: GET /agent/v1/connect (mTLS + WebSocket)<br/>header Unified-Protocol-Version: 1
    GW->>GW: Cert hợp lệ? Lấy server_id từ URI SAN
    GW->>DB: Serial khớp agents.certificate_serial<br/>và chưa revoked?
    AG->>GW: agent.hello (version, host facts)
    GW->>DB: Cập nhật facts, agent connected, server ONLINE
    GW-->>AG: gateway.welcome (heartbeat 30s)

    loop mỗi 30 giây
        AG->>GW: agent.heartbeat (docker_available)
        GW->>DB: touch last_seen_at, giữ ONLINE
    end

    U->>API: GET /servers/:id/containers
    API->>API: Operator.Run (xem 3.6)
    API->>GW: hub.execute(server_id, op)
    GW->>AG: operation.execute {operation_id, type, payload, timeout}
    AG->>AG: Allowlist + kiểm tra server_id + policy + timeout
    AG->>AG: Gọi Docker qua Unix socket
    AG-->>GW: operation.status SUCCEEDED + result
    GW-->>API: result
    API-->>U: danh sách container
```

Mọi message đều bọc trong envelope `{protocol_version, message_id, type, timestamp, correlation_id, payload}`. Gateway từ chối message lệch giờ quá ±5 phút và giới hạn 10 message/giây (burst 50) cho mỗi Agent.

Nếu không nhận heartbeat trong `UNIFIED_AGENT_OFFLINE_AFTER` (mặc định 90 giây, tối thiểu gấp đôi chu kỳ heartbeat), sweeper đánh dấu server OFFLINE.

### 3.6. Phân quyền operation (spec 12.11)

Mọi operation gửi tới Agent đều đi qua `Operator.Run` trong [operations.go](../../apps/api/internal/agent/operations.go). Agent kiểm tra lại các bước ① và ③ trước khi chạy.

```mermaid
flowchart LR
    IN([Operation]) --> A1{"① Allowlist<br/>loại operation<br/>có trong protocol?"}
    A1 -- không --> E1[Từ chối]
    A1 -- có --> A2{"② Policy<br/>vai trò có action<br/>tương ứng?"}
    A2 -- không --> E2[403]
    A2 -- có --> A3{"③ Payload<br/>đúng schema?<br/>container ref, tail 1..2000"}
    A3 -- không --> E3[422]
    A3 -- có --> A4["④ Idempotency<br/>operation_id duy nhất"]
    A4 --> A5["⑤ Approval (P2)<br/>chưa làm"]
    A5 --> SEND([Gửi tới Agent])
```

Các operation đang có (đều chỉ đọc):

| Operation | Endpoint REST | Action cần có |
|---|---|---|
| `docker.info` | `GET /servers/:id/runtime` | `server.runtime.view` |
| `docker.list_containers` | `GET /servers/:id/containers` | `server.runtime.view` |
| `docker.list_networks` | `GET /servers/:id/networks` | `server.runtime.view` |
| `docker.container.logs` | `GET /servers/:id/containers/:container/logs` | `container.logs.view` |

Lỗi từ Agent được đổi thành mã lỗi API: `AGENT_OFFLINE` 409, `AGENT_OUTDATED` 409, `CONTAINER_NOT_FOUND` 404, `DOCKER_UNAVAILABLE` 503, `AGENT_TIMEOUT` 504, `AGENT_OPERATION_FAILED` 502.

Agent cũng tự giới hạn dữ liệu trả về: danh sách container không bao giờ có biến môi trường, label chỉ giữ các tiền tố compose/oci/unified-server, log bị cắt ở 512 KB (mỗi dòng tối đa 8 KB).

### 3.7. Gia hạn và thu hồi chứng chỉ

```mermaid
sequenceDiagram
    participant AG as Agent
    participant GW as Agent Gateway
    participant SG as Signer
    participant DB as PostgreSQL
    actor U as Admin

    Note over AG: Đã qua 2/3 thời hạn (ngày thứ 20 của 30)
    AG->>AG: Tạo key + CSR mới
    AG->>GW: POST /agent/v1/renew (mTLS bằng cert cũ)
    GW->>SG: Ký CSR
    GW->>DB: UPDATE serial WHERE serial = serial cũ<br/>AND chưa revoked
    GW-->>AG: cert mới
    AG->>AG: Lưu cert, đóng kết nối (normal closure)
    AG->>GW: Kết nối lại bằng cert mới

    U->>GW: POST /agents/:id/revoke
    GW->>DB: revoked_at = now() + audit
    GW-->>AG: Đóng WebSocket (policy violation)
    AG->>GW: Thử kết nối lại
    GW-->>AG: 401: serial đã bị thu hồi
    Note over AG: Lỗi vĩnh viễn → Agent dừng thử lại
```

Thu hồi có hiệu lực ngay vì gateway đối chiếu serial với database ở **mọi** kết nối, không phụ thuộc CRL.

### 3.8. Trạng thái server

```mermaid
stateDiagram-v2
    [*] --> PENDING: POST /servers
    PENDING --> ONLINE: Agent register + hello
    ONLINE --> OFFLINE: mất kết nối / quá ngưỡng heartbeat
    OFFLINE --> ONLINE: Agent kết nối lại
    ONLINE --> OFFLINE: revoke
    OFFLINE --> ONLINE: cài lại với token mới
    PENDING --> [*]: DELETE
    OFFLINE --> [*]: DELETE
    ONLINE --> [*]: DELETE (ngắt kết nối Agent)
```

---

## 4. Mô hình tin cậy: ai giữ key nào

```mermaid
flowchart TB
    subgraph RP["Release pipeline (máy dev / CI)"]
        RK["Ed25519 private key<br/>ký binary"]
    end
    subgraph CPH["Control Plane host"]
        SG["signer<br/>Agent CA private key"]
        API["api<br/>CA cert, gateway cert/key,<br/>release PUBLIC key, master key"]
    end
    subgraph V["VPS"]
        AK["Agent private key P-256<br/>(0600, không rời VPS)"]
        RP2["release.pub đã pin"]
    end

    RK -- "ký .sig" --> API
    API -- "phục vụ binary + .sig" --> V
    RP2 -. "xác minh khi cài / upgrade" .-> API
    SG -- "ký cert client 30 ngày" --> AK
```

| Nếu bị chiếm quyền | Kẻ tấn công làm được | Không làm được |
|---|---|---|
| Container API | Xin cert cho server **đã tồn tại** (bị rate limit, có log); gửi các operation có trong allowlist | Lấy CA key; ký binary Agent; chạy lệnh tùy ý qua Agent |
| Database | Đọc hash token, serial | Dùng token (chỉ có hash); giả mạo Agent (không có key) |
| Một VPS | Toàn quyền trên VPS đó (Agent tương đương root qua Docker) | Lấy secret hoặc danh tính của server khác |

Rủi ro còn lại: Control Plane bị chiếm quyền có thể phục vụ một install.sh đã bị sửa cho **lần cài đầu tiên**, vì script và key nhúng trong nó đều do Control Plane phục vụ. Các lần `--upgrade` sau vẫn an toàn nhờ key đã pin. Cách giảm thiểu: đối chiếu fingerprint release key (`make release-fingerprint`) trước khi chạy script. Giải pháp triệt để là tự cập nhật có chữ ký ở P1.

---

## 5. Chưa làm

| Hạng mục | Phase |
|---|---|
| River job queue, CI pipeline | 0 |
| Tích hợp GitHub, webhook | 1 |
| Application, environment, biến môi trường và secret | 1 |
| Build bằng BuildKit, registry đi kèm | 1 |
| Deployment engine, state machine, log deployment | 1 |
| Traefik, domain, HTTPS, health check | 1 |
| Restart/stop/start container, metric host, event WebSocket | 3 |

---

## 6. Chạy thử

```sh
make up                     # tạo key dev, build + ký binary Agent, khởi động stack
make migrate-up
open http://localhost:3000  # setup administrator → Servers → Add server

# Agent trong container (không cần VPS):
make agent-dev TOKEN=usrt_...
make agent-dev-logs

# Agent trên VPS thật khi Control Plane chạy ở máy local (sau NAT):
ssh -N -R 3000:localhost:3000 -R 8443:localhost:8443 root@<IP-VPS>
# rồi chạy lệnh cài đặt từ dashboard trên VPS
```

Xem thêm: [docs/deployment/agent-install.md](../deployment/agent-install.md).
