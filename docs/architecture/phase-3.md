# Phase 3: Vận hành và release (kế hoạch)

> Trạng thái: **kế hoạch, một phần đã làm.** Tài liệu này thiết kế Phase 3 theo [spec.md](../../spec.md) mục 16, nối tiếp [phase-0-1.md](phase-0-1.md) và [phase-2.md](phase-2.md).

Mục tiêu của Phase 3: developer **vận hành ứng dụng mà không cần SSH**, gồm xem log và metric live, restart/stop/start/redeploy, xem lịch sử release và rollback.

---

## 1. Hiện trạng

| Hạng mục Phase 3 | Trạng thái | Ghi chú |
|---|---|---|
| Liệt kê container | **đã làm** | `docker.list_containers`, tab Containers trên trang server |
| Log container | **đã làm một phần** | Lấy `tail` theo yêu cầu, "follow" bằng polling 3 giây. Chưa stream thật qua WebSocket. |
| Network, Docker info | **đã làm** | Mở rộng thêm, ngoài spec |
| Metric live của container | chưa làm | |
| Metric live của host | chưa làm | `server.metrics` có trong allowlist, chưa có code |
| Restart / stop / start | chưa làm | Có tên trong allowlist; cần lưu operation ID và audit |
| Redeploy | chưa làm | Cần deployment engine (Phase 1) |
| Lịch sử release, rollback | chưa làm | Cần release (Phase 1) |
| Chính sách rollback tự động | chưa làm | Đã thiết kế một phần trong [phase-2.md](phase-2.md) mục 3.2 |
| Event WebSocket có phân quyền và kiểm tra `Origin` | chưa làm | |

Restart/stop/start container và metric chỉ dựa vào phần đã có (Agent, Gateway, `Operator.Run`), nên **làm được ngay**, không cần đợi Phase 1–2. Redeploy, release và rollback thì cần deployment engine.

---

## 2. Tổng quan

```mermaid
flowchart LR
    subgraph Browser
        UI["Dashboard"]
    end

    subgraph CP["Control Plane"]
        REST["REST /api/v1"]
        WS["WebSocket /api/v1/ws<br/>Origin + session + phân quyền"]
        BUS["Event bus nội bộ<br/>(in-process)"]
        MET["Metric store<br/>ring buffer trong RAM"]
        OP["Operator.Run<br/>(spec 12.11)"]
        GW["Agent Gateway"]
        PG[(PostgreSQL)]
    end

    subgraph VPS
        AG["Agent"]
        D["Docker"]
    end

    UI -- "restart / stop / start<br/>redeploy / rollback" --> REST
    UI <-- "subscribe / event" --> WS
    REST --> OP --> GW
    GW <==> AG
    AG --> D
    AG -- "metric 15s/30s<br/>docker events<br/>log stream" --> GW
    GW --> BUS
    GW --> MET
    BUS --> WS
    REST --> PG
    MET --> REST
```

Ba luồng dữ liệu mới:

1. **Lệnh** (restart/stop/start): đi qua `Operator.Run`, có audit và idempotency.
2. **Telemetry** (metric, docker events): Agent đẩy lên định kỳ, Control Plane giữ trong RAM, không ghi PostgreSQL (spec 11.5).
3. **Stream** (log follow, trạng thái deployment): đi qua WebSocket tới trình duyệt, chỉ tới người có quyền.

---

## 3. Thiết kế chi tiết

### 3.1. Restart / stop / start container

```mermaid
sequenceDiagram
    actor U as Operator
    participant API as API
    participant DB as PostgreSQL
    participant GW as Gateway
    participant AG as Agent
    participant D as Docker

    U->>API: POST /servers/:id/containers/:c/restart<br/>Idempotency-Key: <uuid>
    API->>API: Operator.Run: allowlist · iam container.restart ·<br/>payload (container ref, timeout 1..300s)
    API->>DB: Transaction: lưu operation (PENDING)<br/>+ audit container.restart.requested
    API->>GW: operation.execute
    GW->>AG: operation.execute
    AG->>AG: Đã có operation_id trong ops store? → trả kết quả cũ
    AG->>AG: Container thuộc Unified Server<br/>hoặc policy cho phép?
    AG->>D: POST /containers/:c/restart?t=10
    AG->>AG: Lưu kết quả vào ops store (fsync)
    AG-->>GW: SUCCEEDED
    GW-->>API: report
    API->>DB: operation SUCCEEDED + audit container.restarted
    API-->>U: 200 + trạng thái container mới
```

Quyết định thiết kế:

- **Endpoint:** spec mục 6.9 định nghĩa `/services/:id/restart` (theo runtime service). Container không do Unified Server quản lý thì không có service. Đề xuất có **cả hai**:
  - `/services/:id/{restart,stop,start}` cho ứng dụng đã deploy;
  - `/servers/:id/containers/:c/{restart,stop,start}` cho container bất kỳ trên server, chỉ Admin trở lên.
- **Quyền:** spec 12.3 cho Operator được restart/stop/start ứng dụng. Thêm action `service.restart`, `service.stop`, `service.start` cho Owner/Admin/Developer/Operator, và `container.manage` (container ngoài Unified Server) chỉ cho Owner/Admin.
- **Bảo vệ chính Agent:** Agent từ chối stop/restart container có label `unified-server.system=true` (ví dụ Traefik), trừ khi operation đó do deployment tạo ra.
- **Idempotency bền vững** (spec 7.6): Agent lưu `operation_id → kết quả` trong `/var/lib/unified-agent/ops/`, giữ 24 giờ hoặc 10.000 bản ghi. Control Plane lưu operation trong bảng `operations` để đối soát khi timeout.
- **Timeout không có nghĩa là lỗi:** nếu API timeout, operation chuyển UNKNOWN, và job đối soát hỏi lại Agent (`GetOperation`) khi nó kết nối lại.
- **UI:** nút trong dropdown của mỗi dòng container; Stop cần xác nhận, với cảnh báo "ứng dụng sẽ ngừng phục vụ traffic".

### 3.2. Metric live

```mermaid
sequenceDiagram
    participant AG as Agent
    participant GW as Gateway
    participant M as Metric store (RAM)
    participant WS as WebSocket hub
    participant UI as Trình duyệt

    loop mỗi 15 giây
        AG->>AG: Đọc /proc: CPU, RAM, disk, network, uptime
        AG->>GW: agent.metrics.host
        GW->>M: append(server_id, sample)
        GW->>WS: publish server.metrics
    end
    loop mỗi 30 giây
        AG->>AG: Docker /containers/:id/stats?stream=false<br/>(song song, giới hạn 8)
        AG->>GW: agent.metrics.containers
        GW->>M: append(container samples)
        GW->>WS: publish container.metrics
    end
    UI->>WS: subscribe server.metrics:<server_id>
    WS-->>UI: 60 mẫu gần nhất (snapshot) rồi các mẫu mới
```

| Metric | Nguồn | Tính toán |
|---|---|---|
| CPU % host | `/proc/stat` | chênh lệch giữa hai lần đọc |
| RAM host | `/proc/meminfo` | `MemTotal - MemAvailable` |
| Disk | `statfs("/")` và thư mục data của Docker | dùng / tổng |
| Network | `/proc/net/dev` (bỏ `lo`, `veth*`, `br-*`, `docker0`) | byte/giây |
| CPU % container | Docker stats | `cpu_delta / system_delta × số CPU` |
| RAM container | Docker stats | `usage - inactive_file` (giống `docker stats`) |
| Restart count, health | Docker inspect | trực tiếp |

- **Lưu trữ:** chỉ ring buffer trong RAM, 15 phút cho mỗi server (60 mẫu host, 30 mẫu cho mỗi container). Không ghi PostgreSQL (spec 11.5). Lịch sử là P1.
- **Kích thước:** 50 server × 30 container × 30 mẫu ≈ 45.000 mẫu, khoảng vài MB. Nằm trong ngân sách 256 MB (spec 2.2).
- **Agent đọc `/proc` trên host:** systemd sandbox (`ProtectSystem=strict`) vẫn cho đọc `/proc`. Cần kiểm tra lại với `ProtectProc` nếu thêm option đó sau này.
- **REST dự phòng:** `GET /servers/:id/metrics` trả mẫu mới nhất cùng buffer, cho client không dùng WebSocket.

### 3.3. WebSocket `/api/v1/ws`

```mermaid
sequenceDiagram
    participant UI as Trình duyệt
    participant WS as WS handler
    participant IAM as iam
    participant BUS as Event bus

    UI->>WS: GET /api/v1/ws (Upgrade)<br/>Cookie unified_session, Origin
    WS->>WS: Origin ∈ UNIFIED_PUBLIC_URL? (chống CSWSH)
    WS->>WS: Session hợp lệ?
    WS-->>UI: 101 Switching Protocols
    UI->>WS: {"type":"subscribe","topic":"deployment.log","id":"<dep>"}
    WS->>IAM: user có quyền xem deployment này?<br/>(cùng organization + action)
    alt có quyền
        WS->>BUS: đăng ký topic
        BUS-->>UI: event…
    else không
        WS-->>UI: {"type":"error","code":"FORBIDDEN"}
    end
    Note over WS: Mỗi 60 giây và khi có event<br/>"role changed" / "session revoked":<br/>kiểm tra lại mọi subscription
    WS-->>UI: close 4401 khi session bị thu hồi
```

Topic (spec 6.10):

| Topic | Khóa | Quyền cần có | Nguồn |
|---|---|---|---|
| `server.status`, `agent.status` | `server_id` | `server.view` | Gateway (connect/disconnect/sweeper) |
| `server.metrics` | `server_id` | `server.runtime.view` | Agent |
| `container.status` | `server_id` | `server.runtime.view` | Agent (Docker events) |
| `container.log` | `server_id` + container | `container.logs.view` | Agent (log stream) |
| `deployment.status`, `deployment.log` | `deployment_id` | `deployment.view` | Worker |
| `build.status`, `build.log` | `build_id` | `deployment.view` | Worker |

Quy tắc:

- **Event bus là in-process**, vì chỉ có một instance Control Plane (spec 2.2). Worker là process riêng, nên event từ worker đi qua PostgreSQL `LISTEN/NOTIFY` (payload nhỏ, chỉ có ID; nội dung đọc từ DB). Không thêm Redis hay NATS (spec 3.4).
- **Backpressure:** mỗi kết nối có buffer 256 message. Client chậm đầy buffer thì bị đóng (close 1008), không để chặn các kết nối khác.
- **Giới hạn:** tối đa 5 kết nối cho mỗi session và 50 subscription cho mỗi kết nối.
- **Không bao giờ gửi secret** qua WebSocket; log đi qua bộ che secret giống log deployment.

### 3.4. Stream log container thật

Hiện tại dashboard poll `docker.container.logs` mỗi 3 giây. Khi có WebSocket, chuyển sang stream:

```mermaid
sequenceDiagram
    participant UI as Trình duyệt
    participant WS as WS hub
    participant GW as Gateway
    participant AG as Agent
    participant D as Docker

    UI->>WS: subscribe container.log (server, container, tail=200)
    WS->>GW: mở stream (operation docker.container.logs, follow=true)
    GW->>AG: operation.execute (stream_id)
    AG->>D: GET /containers/:c/logs?follow=1&tail=200&timestamps=1
    loop
        D-->>AG: frame stdout/stderr
        AG->>AG: gom theo 250ms hoặc 64 KB
        AG->>GW: operation.output {stream_id, lines[]}
        GW->>WS: fan-out tới mọi subscriber của stream
        WS-->>UI: container.log
    end
    UI->>WS: unsubscribe (subscriber cuối cùng)
    WS->>GW: operation.cancel (stream_id)
    GW->>AG: cancel → đóng request Docker
```

- **Dùng chung stream:** nhiều người xem cùng container thì chỉ có một stream từ Agent.
- **Giới hạn trên Agent:** tối đa 8 stream log cùng lúc, mỗi stream tối đa 200 dòng/giây. Vượt quá thì gửi `{"dropped": n}` thay vì làm nghẽn kết nối.
- **Rate limit hiện tại của Gateway** (10 message/giây, burst 50) phải tính riêng cho `operation.output`, nếu không stream log sẽ làm Agent bị ngắt kết nối.
- **Message mới trong protocol:** `operation.output` (Agent → CP) và `operation.cancel` (CP → Agent).

### 3.5. Release, redeploy và rollback

```mermaid
flowchart LR
    R1["Release v1<br/>digest sha256:aa…"] --> R2["Release v2<br/>digest sha256:bb…"]
    R2 --> R3["Release v3<br/>digest sha256:cc…<br/>(lỗi)"]

    D1["Deployment #1<br/>v1 · SUCCEEDED"] -.-> R1
    D2["Deployment #2<br/>v2 · SUCCEEDED"] -.-> R2
    D3["Deployment #3<br/>v3 · FAILED"] -.-> R3
    D4["Deployment #4<br/>trigger ROLLBACK<br/>rollback_of = #3<br/>v2 · SUCCEEDED"] -.-> R2
```

- **Release bất biến:** không bao giờ sửa bản ghi release cũ (spec 8.7). Rollback là **một deployment mới** trỏ tới release cũ, với `trigger_type = ROLLBACK`.
- **Redeploy** (`POST /services/:id/redeploy`): tạo deployment mới với `release_id` của release đang chạy, không build lại. Dùng khi đổi biến môi trường hoặc muốn khởi động lại sạch.
- **Rollback** (`POST /deployments/:id/rollback`): chọn release thành công gần nhất trước release của deployment đó, hoặc một `release_id` do user chọn. Áp lại `config_snapshot` của release đó.
- **Volume không bao giờ bị hoàn nguyên hay xóa.** UI cảnh báo khi release cũ có migration: rollback code không rollback database.
- **Rollback tự động** (spec 8.11): đã thiết kế trong [phase-2.md](phase-2.md) mục 3.2. Phase 3 thêm UI cấu hình `auto_rollback` cho từng environment và hiển thị liên kết "rolled back by #4".

Trang lịch sử release:

| Cột | Nội dung |
|---|---|
| Version | `v3` |
| Commit | SHA ngắn, link GitHub |
| Image | digest rút gọn cho mỗi service |
| Deploy bởi | user hoặc "GitHub webhook" |
| Trạng thái | badge + thời gian |
| Thao tác | Rollback về release này (nếu có quyền) |

### 3.6. Runtime service và đối soát

Bảng `runtime_services` (có sẵn trong migration 000001) là cầu nối giữa ứng dụng và container thật:

- Sau mỗi deployment, worker ghi `runtime_services` (server, release, container_id).
- Agent gửi **Docker events** (`start`, `die`, `health_status`, `oom`) qua `agent.events`. Gateway cập nhật `runtime_services.status` và publish `container.status`.
- Khi Agent kết nối lại, Control Plane chạy **đối soát**: gọi `docker.list_containers` lọc theo label `unified-server.*`, so với `runtime_services` và sửa phần lệch.
- Trang ứng dụng hiển thị service theo từng target: trạng thái, health, restart count, CPU/RAM, cùng các nút thao tác.

---

## 4. Thay đổi cần làm

### 4.1. Database (migration mới)

| Thay đổi | Mục đích |
|---|---|
| Bảng `operations` (id, server_id, type, status, requested_by, idempotency_key, result, error, created_at, completed_at) | Lưu operation có thay đổi state để đối soát và audit |
| `UNIQUE (server_id, idempotency_key)` trên `operations` | Client gửi lại cùng `Idempotency-Key` thì không chạy hai lần |
| `runtime_services.restart_count`, `last_event_at` | Hiển thị trên UI |
| Index `runtime_services(application_id, environment_id)` | Trang ứng dụng |

### 4.2. Protocol

| Message / operation | Chiều | Ghi chú |
|---|---|---|
| `docker.container.restart/stop/start` | CP → Agent | payload: container ref, `timeout_seconds` |
| `agent.metrics.host` | Agent → CP | mỗi 15 giây |
| `agent.metrics.containers` | Agent → CP | mỗi 30 giây, gom theo lô |
| `agent.events` | Agent → CP | Docker events đã lọc |
| `operation.output` | Agent → CP | các đoạn của stream log |
| `operation.cancel` | CP → Agent | dừng stream hoặc operation đang chạy |

### 4.3. Agent

- `internal/metrics`: đọc `/proc` và Docker stats.
- `internal/docker`: restart/stop/start, theo dõi Docker events, log follow.
- `internal/operations`: ops store bền vững, hủy operation, stream output.
- `internal/transport`: vòng lặp đẩy metric, rate limit cho từng loại message.

### 4.4. Control Plane

- `internal/monitoring`: metric store (ring buffer) và `GET /servers/:id/metrics`.
- `internal/realtime` (mới): WebSocket hub, subscription, kiểm tra `Origin`, phân quyền lại định kỳ.
- `internal/runtime`: endpoint restart/stop/start, đối soát runtime service.
- `internal/release`: lịch sử release, rollback.
- `iam`: thêm `service.restart`, `service.stop`, `service.start`, `container.manage`, `deployment.view`, `deployment.rollback`.

### 4.5. Dashboard

- Hook `useRealtime(topic, id)` dùng chung một kết nối WebSocket, tự kết nối lại khi rớt mạng.
- Trang server: biểu đồ CPU/RAM/disk/network 15 phút (sparkline), CPU/RAM theo container trong bảng.
- Trang log: chuyển từ polling sang stream; giữ polling làm dự phòng.
- Nút restart/stop/start trên mỗi dòng container và service.
- Trang ứng dụng: tab Runtime, tab lịch sử Release kèm Rollback.
- Badge trạng thái server/agent cập nhật realtime, không cần reload.

---

## 5. Thứ tự triển khai đề xuất

```mermaid
flowchart LR
    S1["1. Ops store trên Agent<br/>+ bảng operations<br/>+ restart/stop/start"] --> S2["2. Metric host + container<br/>REST trước"]
    S2 --> S3["3. WebSocket hub<br/>status + metrics"]
    S3 --> S4["4. Stream log thật"]
    S4 --> S5["5. Runtime service<br/>+ Docker events<br/>+ đối soát"]
    S5 --> S6["6. Redeploy, lịch sử<br/>release, rollback"]

    P1["Phase 1: deployment engine"] -.cần cho.-> S5
    P1 -.cần cho.-> S6
```

Bước 1–4 làm được **ngay bây giờ**, song song với Phase 1. Bước 5–6 cần deployment engine.

---

## 6. Tiêu chí nghiệm thu và cách kiểm thử

| Tiêu chí (spec mục 16) | Cách kiểm thử |
|---|---|
| Developer vận hành ứng dụng mà không cần SSH | Kịch bản: restart, stop, start, redeploy, xem log và metric một ứng dụng trên VPS "Nhat Quant" chỉ bằng dashboard |
| Developer xem được log runtime và metric live | Ứng dụng in log mỗi giây: log xuất hiện trên dashboard trong vòng 1 giây; biểu đồ CPU tăng khi chạy `stress` trong container |
| Rollback về release trước, ghi lại như deployment mới | Deploy v1 → v2 → rollback: có deployment #3 với `trigger_type = ROLLBACK`, release v1 và v2 không bị sửa |
| Viewer không deploy, restart hay đọc secret được | Test API với vai trò VIEWER: mọi endpoint thay đổi trả 403; GET biến môi trường trả giá trị đã che; subscribe `container.log` bị từ chối |

Test bổ sung:

- Gửi lại cùng `Idempotency-Key` cho restart: container chỉ restart một lần.
- Ngắt mạng Agent giữa lúc restart: operation chuyển UNKNOWN rồi được đối soát đúng khi Agent kết nối lại.
- WebSocket với `Origin: https://evil.example` → bị từ chối khi handshake.
- Thu hồi session khi đang mở WebSocket → kết nối bị đóng với mã 4401.
- Hạ vai trò user từ Operator xuống Viewer khi đang xem log → subscription `container.log` bị hủy.
- 10 tab cùng xem log một container → Agent chỉ mở một stream.

---

## 7. Rủi ro và câu hỏi còn mở

| Vấn đề | Đề xuất |
|---|---|
| Stream log làm vượt rate limit message của Gateway | Tách bucket rate limit riêng cho `operation.output`, gom message trên Agent |
| Docker stats chậm khi có nhiều container | Gọi song song có giới hạn, `stream=false`, bỏ qua container đã dừng |
| Event từ worker tới WebSocket qua process khác | `LISTEN/NOTIFY` chỉ gửi ID; nếu sau này có nhiều instance API thì vẫn dùng được |
| Stop nhầm Traefik hoặc container hệ thống | Label `unified-server.system=true`, Agent từ chối nếu không phải từ deployment |
| Rollback code nhưng database đã migrate | Không tự xử lý được; UI cảnh báo rõ, ghi trong tài liệu |
| Metric mất khi restart Control Plane | Chấp nhận ở MVP (chỉ live); lịch sử là P1 |
