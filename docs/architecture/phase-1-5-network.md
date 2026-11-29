# Phase 1.5: Network & Ingress (kế hoạch)

> Trạng thái: **kế hoạch, chưa triển khai.** Hiện mới có phần đọc (`docker.list_networks`, tab Networks trên trang server). Phase này gom mọi thứ về network vào một chỗ: network trong một VPS, Traefik, domain và HTTPS, firewall, và hướng đi cho network giữa nhiều VPS. Dựa trên [spec.md](../../spec.md) mục 1.4, 8.8, 10 và 12.6.

Mục tiêu: **ứng dụng đã deploy ở Phase 1 chạy online tại domain riêng có HTTPS; các ứng dụng trên cùng VPS bị cô lập với nhau; VPS không mở port nào ngoài 80/443.**

```mermaid
flowchart LR
    P1A["Phase 1 lát A<br/>deploy image"] --> P15["Phase 1.5<br/>Network & Ingress"]
    P1A --> P1B["Phase 1 lát B<br/>GitHub + build"]
    P15 --> P2["Phase 2<br/>Multi-VPS, Compose"]
    P1B --> P2
```

Phase 1.5 chỉ cần lát A của Phase 1 (deploy được container), nên làm song song được với lát B (GitHub, build).

---

## 1. Phạm vi

| Giai đoạn | Nội dung | Thuộc |
|---|---|---|
| **1.5a — Trong một VPS** | Network do Agent quản lý cho từng environment, cô lập ứng dụng, pool địa chỉ, chặn host port | MVP (P0) |
| **1.5b — Ingress** | Agent tự cài Traefik ("Serve domains"), định tuyến domain, HTTPS HTTP-01, kiểm tra DNS | MVP (P0) |
| **1.5c — Firewall và tài liệu** | Cảnh báo Docker bỏ qua UFW, firewall khuyến nghị, VPS sau NAT | MVP (P0) |
| Giữa nhiều VPS: bind vào IP private/Tailscale | Có phê duyệt | P1 (Phase 4) |
| Giữa nhiều VPS: overlay WireGuard | Control Plane điều phối | Sau P1 ([later-p2.md](later-p2.md)) |

Ngoài phạm vi phase này: DNS-01 cho domain nhiều target (Phase 2, vì cần nhiều target), chuyển route khi START_FIRST (Phase 2).

| Hạng mục | Trạng thái |
|---|---|
| Liệt kê network, tab Networks | **đã có** |
| `policy.yaml` chặn host network, host PID/IPC, Docker socket | **đã có** |
| Network do Agent tạo, cô lập theo environment | chưa làm |
| Traefik do Agent quản lý, domain, HTTPS | chưa làm |
| Chặn publish host port | chưa làm |

---

## 2. Giai đoạn 1.5a: network trong một VPS

### 2.1. Mô hình

```mermaid
flowchart TB
    INET(("Internet")) -->|":80 / :443"| TR

    subgraph VPS["VPS"]
        TR["us-traefik<br/>(container hệ thống)"]

        subgraph N1["us-shop-prod"]
            WEB1["web"]
            WRK1["worker"]
            RD1["redis"]
        end

        subgraph N2["us-blog-prod"]
            WEB2["web"]
            DB2["postgres"]
        end

        subgraph NI["us-shop-prod-ingress"]
        end
        subgraph NJ["us-blog-prod-ingress"]
        end

        AG["unified-agent<br/>(process trên host,<br/>không vào network nào)"]
    end

    TR --- NI --- WEB1
    TR --- NJ --- WEB2
    WEB1 --- RD1
    WRK1 --- RD1
    WEB2 --- DB2

    AG -. "docker.sock" .-> N1
    AG -. "docker.sock" .-> N2
```

Mỗi environment của một ứng dụng có **hai** network do Agent tạo:

| Network | Ai tham gia | Mục đích |
|---|---|---|
| `us-<app>-<env>` | mọi service của ứng dụng | service gọi nhau bằng tên (`redis:6379`) qua DNS nội bộ của Docker |
| `us-<app>-<env>-ingress` | Traefik + **chỉ** service có domain | Traefik đi tới service để phục vụ traffic từ Internet |

Hệ quả:

- **Ứng dụng khác nhau không thấy nhau.** `shop/web` không gọi được `blog/postgres`, vì chúng không chung network nào.
- **Database không lộ ra Traefik.** `postgres` chỉ nằm trong `us-blog-prod`.
- **Không container nào publish host port**, trừ Traefik ở 80/443.

> **Cần xác nhận: khác với spec mục 10.** Spec ghi "mỗi VPS có một proxy network dùng chung". Với một network chung, mọi service có domain của mọi ứng dụng nằm cùng một network, nên `shop/web` gọi được thẳng `blog/web` mà không qua Traefik. Thiết kế ở đây là **một network ingress cho mỗi environment**: Traefik tham gia nhiều network, các ứng dụng vẫn bị cô lập. Chi phí: Traefik có thêm một interface cho mỗi environment, chấp nhận được với quy mô 100 ứng dụng (spec 2.2). Nếu đồng ý thì cập nhật spec mục 10.

### 2.2. Tên và label

```text
Tên:    us-<app-slug>-<env-slug>            ví dụ us-shop-prod
        us-<app-slug>-<env-slug>-ingress    ví dụ us-shop-prod-ingress
Label:  unified-server.managed=true
        unified-server.application=<application_id>
        unified-server.environment=<environment_id>
        unified-server.network-role=app | ingress
```

- Agent chỉ sửa hay xóa network có tiền tố `us-` **và** label `unified-server.managed=true`. Network do người dùng tự tạo chỉ được **đọc**.
- Ứng dụng Compose (Phase 2): Agent ghi đè `networks:` trong file Compose để dùng `us-<app>-<env>` với `external: true`, thay vì để Compose tự tạo `<project>_default`. Compose và Dockerfile dùng cùng một mô hình.
- Phase 1 lát A gắn container vào Docker default bridge. Khi phase này xong, deploy kế tiếp của mỗi environment tự chuyển sang network mới.

### 2.3. Vòng đời

```mermaid
sequenceDiagram
    participant W as Worker
    participant AG as Agent
    participant D as Docker

    W->>AG: service.deploy {networks: [us-shop-prod, us-shop-prod-ingress]}
    AG->>D: network us-shop-prod có chưa?
    alt chưa có
        AG->>D: network create (bridge, label, subnet /24 từ pool)
    end
    opt service có domain
        AG->>D: network create us-shop-prod-ingress
        AG->>D: connect us-traefik → us-shop-prod-ingress
    end
    AG->>D: create container, gắn vào network
    Note over W,D: Xóa environment / ứng dụng
    W->>AG: service.retire (container cuối cùng)
    AG->>D: disconnect Traefik, xóa network nếu không còn container
```

- Network được tạo **ngầm** trong lúc deploy. Không có operation `network.create` tùy ý từ API, để allowlist nhỏ (spec 12.11).
- Đối soát (Phase 3) dọn network mồ côi: có label của Unified Server, không còn container, không còn environment tương ứng.

### 2.4. Dải địa chỉ IP

Docker mặc định cấp subnet `/16` cho mỗi bridge network từ `172.17.0.0/12`. Dải đó chỉ đủ khoảng 15 network và hay trùng với mạng nội bộ của nhà cung cấp VPS.

- Agent cấp `/24` cho mỗi network từ pool trong `agent.yaml` (`network_pool`, mặc định `10.201.0.0/16`, tức 256 network).
- Lúc khởi động, Agent kiểm tra pool không trùng route nào trên host. Nếu trùng thì báo lỗi rõ ràng và không tạo network.
- Agent **không** sửa `/etc/docker/daemon.json`. Tài liệu khuyến nghị `default-address-pools` cho network không do Unified Server tạo.

### 2.5. Chặn host port

> **Docker bỏ qua UFW.** Port publish bằng `-p 5432:5432` mở ra Internet **kể cả khi UFW chặn**, vì Docker tự chèn rule vào chain `DOCKER` của iptables, đứng trước rule của UFW.

| Quy tắc | Thực thi |
|---|---|
| Container ứng dụng không publish host port | Control Plane khi tạo cấu hình + `policy.yaml` của Agent (khóa mới `allow_host_ports: false`) |
| Ngoại lệ (ví dụ game server UDP) | `allowed_host_port_bindings` trong `policy.yaml`, bind vào `127.0.0.1` hoặc IP cụ thể, có phê duyệt |
| Không `network_mode: host` | `allow_host_network: false` (**đã có**) |
| Traefik là container duy nhất mở 80/443 | Do code Agent tạo, không đi qua `service.deploy` (mục 3.1) |
| Agent không mở port nào | **Đã có** |

---

## 3. Giai đoạn 1.5b: Ingress (Traefik, domain, HTTPS)

### 3.1. "Serve domains": Agent tự cài Traefik

Người dùng không cần SSH vào VPS để cài Traefik. Mỗi server có công tắc **Serve domains** trên dashboard:

```mermaid
sequenceDiagram
    actor U as Admin
    participant CP as Control Plane
    participant AG as Agent
    participant D as Docker

    U->>CP: Server → bật "Serve domains" (email ACME)
    CP->>CP: iam server.update · server không đánh dấu "sau NAT"?
    CP->>AG: proxy.ensure {acme_email}
    AG->>D: Port 80/443 có ai đang dùng?
    alt port đã bị chiếm (nginx, Traefik khác…)
        AG-->>CP: FAILED PORT_CONFLICT (process/container đang giữ port)
        CP-->>U: "Port 80 đang được nginx dùng" + hướng dẫn
    else trống
        AG->>D: pull traefik@sha256:… (digest ghim trong binary Agent)
        AG->>D: run us-traefik<br/>label unified-server.system=true<br/>bind 80/443, mount config chỉ đọc,<br/>KHÔNG mount docker.sock
        AG-->>CP: SUCCEEDED {traefik_version}
    end
    CP->>CP: servers.serves_domains = true + audit
```

Ba điểm bảo mật:

1. **Phiên bản Traefik do binary Agent quyết định, không phải Control Plane.** Digest được ghim trong Agent, và binary Agent có chữ ký. Nếu Control Plane được gửi image xuống, một Control Plane bị chiếm quyền có thể cài "Traefik" giả, nắm port 80/443 và chứng chỉ của mọi domain. Muốn nâng Traefik thì nâng Agent.
2. **`proxy.ensure` là operation riêng.** Chỉ container hệ thống do chính code Agent tạo mới được bind 80/443. Control Plane không dùng được ngoại lệ đó cho container khác qua `service.deploy`.
3. **Không chiếm port đang có người dùng.** Agent báo xung đột thay vì dừng nginx hay Traefik có sẵn, để không làm sập website đang chạy.

Thêm:

- Tắt "Serve domains" (`proxy.remove`): xóa container Traefik nhưng **giữ `acme.json`**, để bật lại không phải xin chứng chỉ mới (tránh rate limit của Let's Encrypt). Nếu còn domain trỏ vào server thì không cho tắt.
- Traefik chết: Agent tự khởi động lại và báo `proxy_healthy=false` trong heartbeat.
- VPS sau NAT: UI không cho bật "Serve domains", vì Internet không tới được port 80/443 (spec 10).

**Không đặt Traefik trên Control Plane để chuyển traffic xuống VPS.** Cách đó giúp VPS sau NAT phục vụ được domain, nhưng mọi website sẽ sập khi Control Plane sập (phá nguyên tắc 10 của spec), mọi request đi qua Control Plane (không còn vừa 1 vCPU / 1 GB RAM), và thêm một chặng độ trễ. Nếu cần hỗ trợ VPS sau NAT, để thành tùy chọn tunnel riêng về sau, hoặc hướng dẫn dùng Cloudflare Tunnel.

### 3.2. Cấu hình Traefik

```mermaid
flowchart LR
    CP["Control Plane"] -->|"proxy.apply_routes<br/>(qua kênh Agent)"| AG["Agent"]
    AG -->|"ghi file tạm → rename"| CFG[/"/var/lib/unified-agent/traefik/<br/>dynamic/us-shop-prod.yml"/]
    CFG -->|"file provider, watch"| TR["us-traefik"]
    TR -->|"us-shop-prod-ingress"| APP["us-shop-prod-web-r3:3000"]
```

- **Traefik không mount Docker socket và không đọc label** (spec 10). Agent ghi cấu hình động vào thư mục mount chỉ đọc vào Traefik.
- **Một file cho mỗi environment**, ghi atomic (file tạm rồi `rename`), để Traefik không đọc file ghi dở và một environment lỗi không làm hỏng cấu hình của environment khác.
- `proxy.apply_routes` chỉ nhận danh sách route có cấu trúc (hostname, service, port). Không nhận YAML thô từ Control Plane; Agent tự sinh YAML, nên Control Plane không chèn được middleware hay entrypoint tùy ý.
- Cấu hình tĩnh (`traefik.yml`: entrypoint 80/443, redirect HTTP → HTTPS, resolver ACME) do Agent sinh lúc `proxy.ensure`.

Ví dụ file do Agent sinh:

```yaml
http:
  routers:
    us-shop-prod-web:
      rule: "Host(`shop.example.com`)"
      entryPoints: [websecure]
      service: us-shop-prod-web
      tls: { certResolver: letsencrypt }
  services:
    us-shop-prod-web:
      loadBalancer:
        servers:
          - url: "http://us-shop-prod-web-r3:3000"
```

### 3.3. Domain và HTTPS

```mermaid
sequenceDiagram
    actor U as Developer
    participant CP as Control Plane
    participant DNS as DNS công khai
    participant AG as Agent
    participant LE as Let's Encrypt

    U->>CP: POST /environments/:id/domains {hostname, service, port}
    CP->>CP: hostname chưa được dùng? (UNIQUE), target có "Serve domains"?
    U->>CP: POST /domains/:id/verify
    CP->>DNS: resolve A/AAAA
    alt chưa trỏ về IP của target
        CP-->>U: "DNS chưa trỏ đúng: cần A → 203.0.113.10"
    else đúng
        CP->>AG: proxy.apply_routes
        AG->>AG: ghi cấu hình Traefik
        LE->>AG: HTTP-01 challenge (qua Traefik :80)
        AG-->>CP: certificate_status = ISSUED
    end
```

- HTTP-01 cho domain một target. Domain nhiều target cần DNS-01, thuộc Phase 2 ([phase-2.md](phase-2.md) mục 3.7).
- **Kiểm tra DNS trước khi xin chứng chỉ**, để không bị rate limit của Let's Encrypt vì thử sai nhiều lần.
- `acme.json` nằm trong state dir của Agent, quyền 0600.
- Agent báo trạng thái chứng chỉ (ngày hết hạn) trong heartbeat; Phase 4 dùng nó cho cảnh báo "chứng chỉ sắp hết hạn".

---

## 4. Giai đoạn 1.5c: Firewall và tài liệu

Firewall khuyến nghị cho VPS (ghi trong tài liệu cài đặt; Agent **không** tự cấu hình firewall):

```text
inbound:  22/tcp   SSH quản trị (nên giới hạn IP)
          80/tcp, 443/tcp   chỉ server bật "Serve domains"
outbound: 443/tcp (hoặc port Agent Gateway) tới Control Plane
          443/tcp tới registry
```

- VPS sau NAT không cần mở port inbound nào; nó chỉ chạy worker, không phục vụ domain.
- Màn hình "Add server" có tùy chọn "Server này nằm sau NAT", để UI ẩn "Serve domains" và giải thích lý do.
- Thêm mục "Network và firewall" vào [docs/deployment/agent-install.md](../deployment/agent-install.md), có cảnh báo Docker bỏ qua UFW.

---

## 5. Giữa nhiều VPS

### 5.1. MVP: không có mạng private

```mermaid
flowchart TB
    U(("Người dùng")) --> DNS["DNS shop.example.com<br/>A → IP-1, IP-2<br/>(hoặc load balancer ngoài)"]
    DNS --> T1
    DNS --> T2

    subgraph V1["VPS-1"]
        T1["Traefik"] --> A1["shop/web (bản sao 1)"]
    end
    subgraph V2["VPS-2"]
        T2["Traefik"] --> A2["shop/web (bản sao 2)"]
    end
    subgraph V3["VPS-3 (stateful)"]
        DB["postgres + redis<br/>(1 target)"]
    end

    A1 -. "ngoài Unified Server:<br/>VPC / Tailscale / DB bên ngoài" .-> DB
    A2 -. "" .-> DB
```

Theo spec (1.4, 8.8):

- Mỗi target chạy một **bản sao hoàn chỉnh, độc lập**. Service trên các VPS khác nhau **không** có mạng private với nhau.
- Chỉ ứng dụng **stateless** được deploy lên nhiều target. Service có state chạy trên **một** VPS.
- Traffic chia bằng nhiều bản ghi DNS A/AAAA hoặc load balancer ngoài. DNS round-robin **không** nhận biết health.

Nếu ứng dụng ở VPS-1 cần database ở VPS-3, trong MVP người dùng tự chọn:

| Cách | Ưu | Nhược |
|---|---|---|
| Database bên ngoài (RDS, Neon, Supabase…) | an toàn, đơn giản | tốn phí |
| Mạng private của nhà cung cấp (VPC) | nhanh, không lộ Internet | chỉ khi cùng nhà cung cấp, cùng region |
| Tailscale/WireGuard tự cài | chạy giữa mọi nhà cung cấp | tự quản lý |
| Mở port database ra Internet | — | **không khuyến nghị** |

### 5.2. P1: bind vào IP cụ thể

Phase 4 cho phép một service bind vào **một IP cụ thể của host** (IP VPC hoặc IP Tailscale) thay vì `0.0.0.0`, qua `allowed_host_port_bindings` trong `policy.yaml` và có phê duyệt. Đủ để dùng cách 2 và 3 ở trên mà không mở port ra Internet.

### 5.3. Sau P1: overlay WireGuard do Control Plane điều phối

```mermaid
flowchart TB
    subgraph CP["Control Plane"]
        COORD["Network coordinator<br/>• cấp IP overlay 100.88.x.y<br/>• phân phối public key<br/>• ACL: ai gọi được service nào"]
    end

    subgraph V1["VPS-1 (IP public)"]
        W1["wg0 100.88.0.1"] --- S1["shop/web"]
    end
    subgraph V2["VPS-2 (IP public)"]
        W2["wg0 100.88.0.2"] --- S2["shop/web"]
    end
    subgraph V3["VPS-3 (sau NAT)"]
        W3["wg0 100.88.0.3"] --- S3["postgres<br/>(export cho shop)"]
    end

    COORD -. "qua kênh Agent mTLS" .-> W1
    COORD -. "" .-> W2
    COORD -. "" .-> W3
    W1 <==> W2
    W1 <==> W3
    W2 <==> W3
```

- Control Plane **chỉ điều phối** (IP, public key, ACL) qua kết nối Agent sẵn có. Private key WireGuard do Agent tạo và giữ trên VPS.
- **Export tường minh:** service phải được đánh dấu "export cho ứng dụng X" thì mới gọi được từ VPS khác. Mặc định chặn.
- DNS nội bộ: `<service>.<env>.<app>.us.internal` → IP overlay của VPS chạy service.
- VPS sau NAT kết nối ra VPS có IP public (keepalive giữ NAT mapping). Hai VPS cùng sau NAT cần relay.

Trở ngại phải giải quyết trước:

| Vấn đề | Chi tiết |
|---|---|
| Quyền | Tạo `wg0` cần `CAP_NET_ADMIN`; Agent hiện không có capability nào. Cần helper riêng chạy root, giống unit tự cập nhật ([phase-4.md](phase-4.md) mục 4.7) |
| Bề mặt tấn công | VPS bị chiếm quyền có đường mạng tới VPS khác; ACL phải mặc định chặn |
| Firewall | Cần một port UDP inbound (ví dụ 51820) trên VPS có IP public |
| Container ↔ overlay | Route qua host, hoặc proxy nhỏ của Agent chuyển tiếp port đã export |
| Spec | Mục 1.4 đặt "private networking giữa các VPS" ngoài MVP |

---

## 6. Thay đổi cần làm

| Nơi | Thay đổi |
|---|---|
| Migration | `servers.serves_domains BOOLEAN DEFAULT FALSE`, `servers.behind_nat BOOLEAN DEFAULT FALSE`, `servers.proxy_status` |
| `packages/protocol` | Operation `proxy.ensure`, `proxy.remove` (mới, thêm vào allowlist); payload `proxy.apply_routes` có cấu trúc; `networks` trong `service.deploy`; `network_role` trong `NetworkSummary`; `proxy_healthy`, chứng chỉ sắp hết hạn trong heartbeat |
| `agent/internal/docker` | `EnsureNetwork`, `RemoveNetworkIfUnused`, kiểm tra port 80/443 đang bị chiếm |
| `agent/internal/proxy` | Chạy và giám sát `us-traefik`, sinh `traefik.yml` và file động, ghi atomic, digest Traefik ghim sẵn |
| `agent/internal/policy` | `allow_host_ports`, `allowed_host_port_bindings` |
| `agent/internal/config` | `network_pool` |
| `deployments/agent/policy.yaml` | Thêm hai khóa policy, mặc định chặn |
| Unit systemd | `ReadWritePaths` thêm thư mục Traefik (đã nằm trong `/var/lib/unified-agent`, không cần đổi) |
| `apps/api/internal/domain` | CRUD domain, kiểm tra DNS, trạng thái chứng chỉ |
| `apps/api/internal/server` | Bật/tắt "Serve domains", cờ "sau NAT" |
| `iam` | `domain.manage` (Owner, Admin, Developer), `server.update` cho "Serve domains" |
| Dashboard | Công tắc "Serve domains" và trạng thái Traefik trên trang server; tab Domains trên environment; tab Networks nhóm theo ứng dụng / "không do Unified Server quản lý" |
| Tài liệu | Mục network và firewall trong `agent-install.md` |

---

## 7. Thứ tự triển khai

```mermaid
flowchart LR
    S1["1. Policy chặn host port<br/>+ network_pool"] --> S2["2. EnsureNetwork<br/>us-app-env khi deploy"]
    S2 --> S3["3. proxy.ensure / remove<br/>Serve domains"]
    S3 --> S4["4. Network ingress<br/>+ proxy.apply_routes"]
    S4 --> S5["5. Domain + kiểm tra DNS<br/>+ HTTP-01"]
    S5 --> S6["6. UI + tài liệu firewall"]
```

---

## 8. Tiêu chí nghiệm thu

| Tiêu chí | Cách kiểm thử |
|---|---|
| Ứng dụng chạy online tại domain riêng có HTTPS trên một VPS do Agent quản lý (tiêu chí của spec Phase 1) | `https://<domain>` trỏ về VPS "Nhat Quant" trả 200, chứng chỉ Let's Encrypt hợp lệ |
| VPS không mở port inbound nào ngoài 80/443; Agent không mở port nào (tiêu chí của spec Phase 1) | `ss -tlnp` trên VPS |
| Bật "Serve domains" không cần SSH | Bấm trên dashboard → `us-traefik` chạy |
| Port 80 đã bị nginx chiếm → báo xung đột, nginx vẫn chạy | Cài nginx trước, bật "Serve domains" |
| `shop/web` không gọi được `blog/postgres` hay `blog/web` | `docker exec` vào `shop/web`, `nc -z` tới các container kia |
| Service có `ports: ["5432:5432"]` bị từ chối | Qua API → 422; gửi thẳng qua hub → Agent từ chối |
| Control Plane không cài được image Traefik khác | Gửi `proxy.ensure` kèm image khác → Agent bỏ qua, dùng digest ghim sẵn |
| Xóa environment dọn network | `us-<app>-<env>` và `-ingress` biến mất; network do người dùng tạo vẫn còn |
| Pool trùng route của host | Agent báo lỗi rõ ràng lúc khởi động |
| DNS chưa trỏ đúng → không xin chứng chỉ | Domain trỏ sai IP → `verify` báo lỗi, không có request tới Let's Encrypt |

---

## 9. Rủi ro và câu hỏi còn mở

| Vấn đề | Đề xuất |
|---|---|
| Ingress theo environment khác spec mục 10 | Cần xác nhận; nếu đồng ý thì sửa spec |
| VPS đã có nginx/Traefik phục vụ site khác | MVP: báo xung đột. Về sau: chế độ "Traefik sau proxy có sẵn" (port khác, người dùng tự trỏ) |
| Traefik bị lỗ hổng, cần vá gấp | Phải phát hành Agent mới (digest ghim trong binary); Phase 4 có tự cập nhật nên vá nhanh được |
| Docker default bridge ở Phase 1 lát A | Tạm thời; deploy đầu tiên sau Phase 1.5 tự chuyển sang network mới, ghi trong log deployment |
| Nhiều environment → Traefik có nhiều interface | Ổn ở quy mô spec (100 ứng dụng); đo lại nếu vượt |
