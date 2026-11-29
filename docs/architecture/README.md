# Kiến trúc và lộ trình

Đặc tả gốc: [spec.md](../../spec.md) (mục 16: roadmap, mục 17: Definition of Done).

| Tài liệu | Phạm vi | Trạng thái |
|---|---|---|
| [phase-0-1.md](phase-0-1.md) | Phase 0 (nền tảng) + Phase 1 phần server và Agent | **đã triển khai** |
| [phase-1-deploy.md](phase-1-deploy.md) | Phase 1 phần còn lại: application, deploy, GitHub, build | kế hoạch |
| [phase-1-5-network.md](phase-1-5-network.md) | Phase 1.5 Network & Ingress: network trong VPS, Traefik, domain, HTTPS, firewall, network giữa nhiều VPS | kế hoạch |
| [phase-2.md](phase-2.md) | Multi-VPS, Compose, zero-downtime | kế hoạch |
| [phase-3.md](phase-3.md) | Vận hành và release: thao tác container, metric, WebSocket, rollback | kế hoạch, một phần đã làm |
| [phase-4.md](phase-4.md) | Bản production đầu tiên (P1) | kế hoạch |
| [later-p2.md](later-p2.md) | Cải tiến P2: phê duyệt, tự động hóa, sao lưu dữ liệu | định hướng |

```mermaid
flowchart LR
    P0["Phase 0<br/>Nền tảng<br/>✅"] --> P1a["Phase 1a<br/>Server + Agent<br/>✅"]
    P1a --> P1b["Phase 1b<br/>Deploy đầu tiên"]
    P1b --> P15["Phase 1.5<br/>Network & Ingress"]
    P15 --> P2["Phase 2<br/>Multi-VPS, Compose,<br/>zero-downtime"]
    P1b --> P2
    P2 --> P3["Phase 3<br/>Vận hành, release"]
    P3 --> MVP{{"MVP<br/>(spec 17)"}}
    MVP --> P4["Phase 4<br/>Production (P1)"]
    P4 --> P2x["P2"]

    P1a -. "làm song song được:<br/>restart/stop/start,<br/>metric, WebSocket" .-> P3
```

Các sơ đồ dùng Mermaid: GitHub hiển thị trực tiếp; trong VS Code cần extension "Markdown Preview Mermaid Support".
