# Phase 4: Bản production đầu tiên (P1) (kế hoạch)

> Trạng thái: **kế hoạch, chưa triển khai.** Tài liệu này thiết kế Phase 4 theo [spec.md](../../spec.md) mục 16. Phase 0–3 là MVP; Phase 4 hoàn thiện mọi module P1 ở mục 2.1 để có bản dùng được cho production.

```mermaid
flowchart LR
    MVP["MVP<br/>Phase 0–3"] --> P4

    subgraph P4["Phase 4 (P1)"]
        direction TB
        A["Quyền chi tiết<br/>team · environment · server<br/>environment được bảo vệ"]
        B["API token cho CI"]
        C["SSH không cần agent"]
        D["Container exec"]
        E["Lịch sử metric<br/>+ cảnh báo"]
        F["Thông báo"]
        G["Agent tự cập nhật"]
        H["Sao lưu / khôi phục<br/>Control Plane"]
        I["Gia cố bảo mật<br/>+ tài liệu"]
    end
```

---

## 1. Hạng mục

| # | Hạng mục | Module (spec 2.1) | Spec liên quan |
|---|---|---|---|
| 4.1 | Team, phân quyền theo environment/server, environment được bảo vệ | Teams & Fine-grained Access | 12.3, 12.11 |
| 4.2 | API token cho CI | API Tokens | 6.15 |
| 4.3 | Chế độ SSH không cần agent | Agentless SSH Mode | 3.2, 3.3, 7.8, 12.5 |
| 4.4 | Container exec (có đặc quyền, có audit) | Container Exec | 6.9 |
| 4.5 | Lịch sử metric và cảnh báo cơ bản | Metrics History & Alerts | 11.5 |
| 4.6 | Thông báo | Notifications | 2.1 |
| 4.7 | Agent tự cập nhật có chữ ký và rollback tự động | Agent Self-update | 12.4 |
| 4.8 | Sao lưu và khôi phục Control Plane | Control Plane Backup & Recovery | 12.10 |
| 4.9 | Gia cố bảo mật và tài liệu | — | 12 |

---

## 2. Thiết kế chi tiết

### 4.1. Quyền chi tiết và environment được bảo vệ

Bảng `teams`, `team_members`, `role_bindings` đã có trong migration 000001. MVP chỉ dùng `role_bindings` với `subject_type = USER`, `resource_type = PROJECT`.

```mermaid
flowchart TD
    REQ["Principal muốn làm action A<br/>trên resource R"] --> COL["Thu thập vai trò:<br/>• vai trò organization<br/>• binding của user<br/>• binding của các team chứa user"]
    COL --> SCOPE["Lọc binding áp dụng cho R:<br/>organization → project → application<br/>→ environment, và server"]
    SCOPE --> MAX["Vai trò hiệu lực = vai trò cao nhất"]
    MAX --> PROT{"R là environment<br/>được bảo vệ và A là deploy?"}
    PROT -- không --> CAN{"iam.Can(vai trò, A)?"}
    PROT -- có --> EXP{"Có binding tường minh<br/>trên chính environment này?"}
    EXP -- không --> DENY[403 PROTECTED_ENVIRONMENT]
    EXP -- có --> CAN
    CAN -- có --> ALLOW[Cho phép]
    CAN -- không --> DENY2[403 FORBIDDEN]
```

- **Kế thừa:** binding ở project áp dụng cho mọi application và environment bên dưới. Binding ở server chỉ áp dụng cho operation lên server đó (ví dụ `container.manage`).
- **Environment được bảo vệ** (`environments.is_protected`, cột đã có): vai trò kế thừa từ organization hay project **không đủ** để deploy. Phải có binding tường minh trên environment đó, kể cả Admin. Owner vẫn được, nhưng có audit riêng.
- **Phân quyền lại khi đổi quyền:** đổi binding sẽ phát event `iam.changed`, WebSocket hub kiểm tra lại subscription (đã thiết kế trong [phase-3.md](phase-3.md) mục 3.3).
- **Cache:** tính quyền mỗi request bằng một truy vấn; không cache ở MVP vì quy mô nhỏ (50 user đồng thời, spec 2.2).
- **UI:** trang Team & Access → Members, Teams, Role bindings; trên environment có công tắc "Protected" và danh sách ai được deploy.

### 4.2. API token cho CI

Bảng `api_tokens` đã có (`token_hash`, `scopes JSONB`, `expires_at`, `revoked_at`).

```mermaid
sequenceDiagram
    actor A as Admin
    participant API as API
    participant CI as GitHub Actions
    participant DB as PostgreSQL

    A->>API: POST /api-tokens {name, scopes, expires_in}
    API->>DB: lưu SHA-256(token), scopes + audit
    API-->>A: usat_… (chỉ hiển thị một lần)
    A->>CI: lưu vào secret của repo

    CI->>API: POST /environments/:id/deployments<br/>Authorization: Bearer usat_…
    API->>DB: hash khớp? chưa hết hạn? chưa thu hồi?
    API->>API: scope cho phép deployments:create trên environment này?
    API->>DB: tạo deployment (trigger API) + last_used_at + audit
```

- Định dạng `usat_` + base64url(32 byte), giống registration token (`usrt_`), để công cụ quét secret nhận diện được.
- **Scope** dạng `{"action": "deployments:create", "environments": ["<id>"]}`. Không có scope "toàn quyền". Scope tối thiểu cho CI là `deployments:create` trên đúng environment (spec 6.15).
- Token **không** dùng được cho endpoint quản lý user, token, quyền hay setup.
- Request bằng Bearer token không cần CSRF (không dùng cookie). Middleware phải từ chối request có **cả** cookie và Bearer để tránh nhầm lẫn.
- Hết hạn mặc định 90 ngày, tối đa 1 năm; UI hiển thị `last_used_at`.

### 4.3. Chế độ SSH không cần agent

```mermaid
flowchart LR
    subgraph CP["Control Plane"]
        ENG["Deployment engine"] --> IF{{"ServerExecutor<br/>(spec 7.8)"}}
        IF --> AE["AgentExecutor<br/>(đã có)"]
        IF --> SE["SSHExecutor<br/>(mới)"]
        POL["Policy check<br/>chỉ ở Control Plane"] --> SE
    end
    AE ==>|"Agent kết nối ra"| VA["VPS có Agent"]
    SE ==>|"SSH vào :22"| VB["VPS không có Agent"]
    VB --> DS["docker system dial-stdio<br/>→ Docker Engine API"]
```

- **Cùng interface** `ServerExecutor` (spec 7.8), nên deployment engine không biết server dùng chế độ nào.
- **Docker qua SSH:** chạy `docker system dial-stdio` trên một phiên SSH, rồi dùng chính Docker client của Agent qua kết nối đó. Code đọc container, log, deploy dùng lại được.
- **Compose qua SSH:** đồng bộ file vào `/opt/unified-server/apps/` bằng SFTP, chạy `docker compose` qua SSH.
- **Host key:** lần đầu kết nối hiển thị fingerprint, admin xác nhận (`POST /servers/:id/trust-host-key`), lưu vào `servers.ssh_host_key_fingerprint`. Sai fingerprint thì **chặn** (spec 3.2).
- **Credential** (`server_credentials`, đã có): private key hoặc mật khẩu được mã hóa; chỉ giải mã trong worker khi mở phiên SSH.
- **Mức bảo đảm thấp hơn**, ghi rõ trên UI và trong tài liệu:
  - user deployment trong nhóm `docker` là tương đương root;
  - không có policy cục bộ, chỉ Control Plane kiểm tra;
  - VPS phải mở SSH inbound cho Control Plane;
  - không có telemetry realtime: metric và trạng thái lấy bằng polling.
- Không bao giờ có endpoint cho frontend chạy lệnh SSH tùy ý (spec 3.2).

### 4.4. Container exec

```mermaid
sequenceDiagram
    actor U as User có quyền exec
    participant WS as WebSocket /api/v1/exec
    participant API as API
    participant AG as Agent
    participant D as Docker

    U->>WS: mở terminal (environment, service)
    WS->>API: Origin · session · iam container.exec ·<br/>environment bật exec?
    API->>API: audit container.exec.started (user, container, IP)
    API->>AG: operation container.exec {container, cmd: ["/bin/sh"], tty}
    AG->>AG: container có label unified-server.managed?<br/>không phải container hệ thống?
    AG->>D: exec create + attach (không privileged, không chạy dưới root nếu image có USER)
    loop phiên
        U-->>D: stdin / stdout qua WS ↔ Gateway ↔ Agent
    end
    API->>API: audit container.exec.ended (thời lượng, byte)
```

- **Mặc định tắt.** Owner bật cho từng environment (spec 6.9). Quyền `container.exec` được cấp riêng, không có trong vai trò mặc định.
- **Chỉ shell trong container ứng dụng**, không bao giờ trên host, không với container hệ thống (Traefik, BuildKit).
- Phiên tự đóng sau 15 phút không hoạt động hoặc tối đa 2 giờ; đóng ngay khi session hoặc quyền bị thu hồi.
- Audit ghi thời điểm, người, container, thời lượng. Ghi lại toàn bộ nội dung phiên là tùy chọn của Owner (có thể chứa secret, nên mặc định tắt).
- Đây là operation có tính tương tác; cần thêm cơ chế stream hai chiều trên protocol Agent (mở rộng `operation.output` của Phase 3 với `operation.input`).

### 4.5. Lịch sử metric và cảnh báo

- **Tổng hợp theo phút:** Control Plane gộp ring buffer (Phase 3) thành min/avg/max mỗi phút, ghi theo lô vào bảng `metric_minutes` mỗi phút một lần (spec 18.4: tránh ghi PostgreSQL tần suất cao).
- **Lưu 30 ngày** (spec 2.2). Dùng partition theo ngày để xóa nhanh bằng `DROP PARTITION`.
- Ước tính: 50 server × (1 host + 30 container) × 1440 phút ≈ 2,2 triệu dòng mỗi ngày. Nếu quá nặng cho 1 GB RAM, giảm metric container xuống 5 phút.

Cảnh báo cơ bản:

| Quy tắc | Điều kiện mặc định |
|---|---|
| Server offline | Agent mất kết nối quá 2 phút |
| Docker không khả dụng | heartbeat báo `docker_available = false` |
| Disk đầy | disk > 90% trong 5 phút |
| RAM cao | RAM host > 90% trong 10 phút |
| Container restart liên tục | > 3 lần restart trong 10 phút |
| Health check lỗi | service `unhealthy` quá 2 phút |
| Chứng chỉ sắp hết hạn | chứng chỉ domain còn < 14 ngày |
| Deployment thất bại | mọi deployment FAILED hoặc ROLLED_BACK |

Mỗi cảnh báo có trạng thái FIRING/RESOLVED và chỉ gửi thông báo khi đổi trạng thái (không spam).

### 4.6. Thông báo

```mermaid
flowchart LR
    EV["Event<br/>deployment.failed<br/>alert.firing<br/>agent.revoked…"] --> RULE["Quy tắc thông báo<br/>(project / environment / server)"]
    RULE --> Q["Job River<br/>notification.send<br/>retry có backoff"]
    Q --> E["Email (SMTP)"]
    Q --> DC["Discord webhook"]
    Q --> SL["Slack webhook"]
    Q --> TG["Telegram bot"]
```

- URL webhook và token bot được lưu **mã hóa** (là secret).
- Nội dung không bao giờ chứa secret; chỉ có tên, trạng thái và link tới dashboard.
- Kênh có nút "Gửi thử". Lỗi gửi liên tục thì đánh dấu kênh lỗi trên UI.

### 4.7. Agent tự cập nhật

```mermaid
sequenceDiagram
    participant CP as Control Plane
    participant AG as Agent (v1)
    participant SD as systemd
    participant AG2 as Agent (v2)

    CP->>AG: agent.update_available {version, url, sig_url}
    AG->>CP: tải binary + .sig
    AG->>AG: Xác minh Ed25519 với /etc/unified-agent/release.pub<br/>(key đã pin, không phải key từ Control Plane)
    AG->>AG: Ghi binary mới, giữ bản cũ (.previous)<br/>ghi marker "pending v2, deadline +5 phút"
    AG->>SD: restart
    SD->>AG2: khởi động v2
    AG2->>CP: kết nối + hello (v2)
    alt kết nối và health check OK trong 5 phút
        AG2->>AG2: xóa marker → cập nhật thành công
    else không kết nối được / crash loop
        SD->>SD: unified-agent-rollback.timer hết hạn
        SD->>AG: khôi phục .previous, restart v1
        AG->>CP: báo cập nhật thất bại
    end
```

- **Vấn đề quyền:** Agent chạy dưới user không phải root và không ghi được `/usr/local/bin` (do `ProtectSystem=strict`). Đề xuất một **unit cập nhật riêng** `unified-agent-update.service` chạy dưới root, chỉ làm một việc: xác minh chữ ký rồi thay binary. Agent chỉ tải file vào state dir và kích hoạt unit đó qua một file marker (`.path` unit), không có quyền root trực tiếp.
- **Rollback tự động:** một systemd timer kiểm tra marker sau 5 phút; nếu chưa bị xóa (v2 chưa kết nối thành công) thì khôi phục bản cũ.
- **Giải quyết rủi ro còn lại của Phase 1:** khi đã có tự cập nhật, Agent không cần chạy lại install.sh do Control Plane phục vụ để nâng cấp nữa. Mọi bản mới đều được xác minh bằng key đã pin lúc cài.
- Admin chọn chính sách: tự động, hỏi trước, hoặc tắt; có thể cập nhật theo đợt (vài server trước).

### 4.8. Sao lưu và khôi phục Control Plane

| Thành phần | Mất thì sao | Sao lưu |
|---|---|---|
| PostgreSQL | mất toàn bộ cấu hình, lịch sử | `pg_dump` hằng ngày, giữ 7 bản |
| Master key | **mọi secret không khôi phục được** | sao lưu một lần, lưu **tách riêng** khỏi bản dump |
| Agent CA key + cert | phải đăng ký lại mọi Agent | sao lưu một lần, lưu tách riêng |
| Gateway cert/key | Agent không nhận ra gateway (fingerprint đã pin) | sao lưu cùng CA |
| Release public key | install.sh mới không xác minh được | public, sao lưu được ở bất cứ đâu |
| Registry đi kèm | phải build lại image | tùy chọn; release giữ digest nên build lại được |

- Lệnh `unified-server backup` tạo một file dump đã mã hóa, kèm hướng dẫn rõ: **ba thứ phải lưu ở ba nơi khác nhau** (spec 12.10).
- Lệnh `unified-server restore` trên host mới; sau khi khôi phục, Agent kết nối lại **không cần đăng ký lại**, vì CA, gateway cert và serial trong DB đều giữ nguyên.
- Nếu đổi hostname/IP của Control Plane khi khôi phục: Agent cần biết URL mới. Đề xuất cho phép cập nhật `control_plane_url` bằng một message có chữ ký từ gateway cũ trước khi chuyển, hoặc dùng DNS name thay vì IP ngay từ đầu.
- Tài liệu: `docs/deployment/backup-restore.md`, có bài tập khôi phục thử.

### 4.9. Gia cố bảo mật và tài liệu

- Xoay vòng master key (spec 12.10): bọc lại data key bằng key mới, giữ key cũ cho tới khi xong.
- Xoay vòng Agent CA: chạy song song CA cũ và mới, Agent gia hạn sang CA mới, rồi thu hồi CA cũ.
- MFA TOTP tùy chọn (spec 12.2).
- Database role cho audit: chỉ INSERT và SELECT trên `audit_events` (spec 12.8). Kiểm tra lại quyền role của ứng dụng.
- Content Security Policy, HSTS, cookie `Secure` khi chạy HTTPS (spec 12.9).
- Rà soát bảo mật: chạy `/security-review`, fuzz parser envelope và parser Compose, kiểm thử cô lập organization.
- Tài liệu: `docs/security/threat-model.md`, hướng dẫn nâng cấp, `docs/agent-protocol/`, OpenAPI trong `docs/api/`.

---

## 3. Thay đổi database

| Thay đổi | Hạng mục |
|---|---|
| Dùng `role_bindings` với `subject_type = TEAM`, `resource_type` ∈ APPLICATION/ENVIRONMENT/SERVER | 4.1 |
| `api_tokens` (đã có) | 4.2 |
| `server_credentials` (đã có), `servers.ssh_host_key_fingerprint` (đã có) | 4.3 |
| `environments.exec_enabled BOOLEAN DEFAULT FALSE` | 4.4 |
| `metric_minutes` (partition theo ngày), `alert_rules`, `alerts` | 4.5 |
| `notification_channels` (`encrypted_config`), `notification_rules` | 4.6 |
| `agent_releases` (version, sha256, đã phát hành lúc nào), `agents.update_policy` | 4.7 |

---

## 4. Thứ tự triển khai đề xuất

```mermaid
flowchart LR
    S1["1. Quyền chi tiết<br/>+ protected env"] --> S2["2. API token"]
    S2 --> S3["3. Sao lưu/khôi phục"]
    S3 --> S4["4. Agent tự cập nhật"]
    S4 --> S5["5. Metric lịch sử<br/>+ cảnh báo<br/>+ thông báo"]
    S5 --> S6["6. Container exec"]
    S6 --> S7["7. SSH không cần agent"]
    S7 --> S8["8. Gia cố + tài liệu"]
```

Lý do thứ tự:

- **Quyền và API token trước:** CI là cách dùng chính trong production, và mọi tính năng sau đều cần quyền chi tiết.
- **Sao lưu và tự cập nhật sớm:** đây là hai thứ không thể thiếu khi có người dùng thật; tự cập nhật còn đóng lại rủi ro install.sh của Phase 1.
- **SSH để gần cuối:** nó là phương án dự phòng, mức bảo đảm thấp hơn và tốn công nhất.

---

## 5. Tiêu chí nghiệm thu (spec mục 16)

| Tiêu chí | Cách kiểm thử |
|---|---|
| CI pipeline deploy bằng API token có phạm vi | GitHub Actions workflow mẫu dùng `usat_…` chỉ có `deployments:create` trên Staging; thử deploy Production → 403 |
| Chỉ vai trò được phép mới deploy được lên Production được bảo vệ | Admin không có binding trên Production → 403 `PROTECTED_ENVIRONMENT`; Developer có binding → được |
| Server không có Agent deploy được qua SSH | VM chỉ có SSH + Docker; deploy cùng ứng dụng ở Phase 1; sai host key → bị chặn |
| Control Plane khôi phục được trên host mới từ bản sao lưu, Agent kết nối lại không cần đăng ký lại | Sao lưu → xóa host → khôi phục trên host mới cùng DNS name → mọi server ONLINE lại trong 2 phút |

Test bổ sung:

- Agent tự cập nhật lên một binary cố tình crash: tự rollback về bản cũ trong 5 phút, server ONLINE lại.
- Agent nhận binary ký bằng key khác: từ chối, không restart.
- Container exec khi environment chưa bật: 403; khi đang exec mà bị thu hồi quyền: phiên đóng ngay.
- Thông báo Slack không chứa giá trị secret nào.

---

## 6. Rủi ro và câu hỏi còn mở

| Vấn đề | Đề xuất |
|---|---|
| Agent tự cập nhật cần quyền root mà Agent không có | Unit cập nhật riêng chạy root, chỉ xác minh và thay binary; Agent chỉ thả file |
| Control Plane đổi địa chỉ khi khôi phục | Khuyến nghị dùng DNS name ngay từ đầu; thêm message đổi URL có chữ ký |
| Metric lịch sử quá nặng cho 1 GB RAM | Giảm độ phân giải metric container; partition theo ngày |
| SSH mode làm tăng bề mặt tấn công | Ghi rõ là mức bảo đảm thấp hơn; khuyến nghị Agent cho mọi server có thể cài |
| Container exec có thể làm lộ secret | Mặc định tắt, quyền riêng, audit, phiên có giới hạn thời gian |
