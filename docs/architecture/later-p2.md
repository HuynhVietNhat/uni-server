# Sau P1: các cải tiến P2 (định hướng)

> Trạng thái: **định hướng, chưa lên lịch.** Spec không gán các module P2 vào phase nào (mục 16 chỉ có Phase 0–4). Tài liệu này ghi lại hướng thiết kế để các phase trước không chặn đường chúng.

| Module P2 (spec 2.1) | Mô tả |
|---|---|
| Approval Workflow | Phê duyệt deployment production |
| Automation | Job định kỳ và webhook |
| Application Data Backup | Sao lưu và khôi phục persistent volume |

Ngoài ra spec có nhắc các hướng mở rộng về sau: BLUE_GREEN (8.4), cấp chứng chỉ tập trung (10), KMS/HSM (12.10), rootless Docker (12.4), quét lỗ hổng image (12.7), object storage cho log (5.5), OIDC (12.2), thêm Git provider, registry, reverse proxy, runtime (18.5).

---

## 1. Approval Workflow

Đây là bước ⑤ của lớp phân quyền operation (spec 12.11), đã có chỗ sẵn từ Phase 1.

```mermaid
sequenceDiagram
    actor D as Developer
    participant API as API
    actor R as Người duyệt
    participant W as Worker

    D->>API: POST /environments/prod/deployments
    API->>API: ①–④ qua; ⑤ quy tắc: Production cần 1 người duyệt khác người tạo
    API->>API: deployment AWAITING_APPROVAL + thông báo
    R->>API: POST /deployments/:id/approve
    API->>API: người duyệt ≠ người tạo? có quyền deployment.approve?
    API->>W: enqueue deployment.run
    Note over API: Hết hạn sau 24 giờ → CANCELLED
```

- Quy tắc theo loại operation × environment (spec 12.11, hàng P2): ví dụ "deploy Production cần 1 người duyệt", "container exec trên Production cần 1 người duyệt".
- Người tạo không tự duyệt được. Mọi lần duyệt/từ chối đều có audit.
- Cần thêm trạng thái `AWAITING_APPROVAL` vào state machine (trước QUEUED) và loại nó khỏi unique index deployment đang hoạt động.
- Trigger không phải người (webhook, API token) cũng phải qua duyệt nếu quy tắc yêu cầu.

## 2. Automation

- **Job định kỳ:** chạy một lệnh đã cấu hình trong container dùng một lần từ image của release đang chạy (giống lệnh pre-deploy, spec 8.10), theo lịch cron. Dùng River periodic job. Không có lệnh tùy ý: lệnh nằm trong cấu hình environment và có audit khi đổi.
- **Webhook đi ra:** gửi event (deployment xong, cảnh báo) tới URL do user cấu hình, ký HMAC để bên nhận xác minh. Dùng chung hạ tầng với Thông báo (Phase 4).
- **Webhook đi vào:** URL riêng cho từng environment để hệ thống khác kích hoạt redeploy. Thực chất là API token có scope rất hẹp.

## 3. Application Data Backup

```mermaid
flowchart LR
    SCHED["Lịch sao lưu<br/>(River periodic)"] --> AG["Agent: volume.backup"]
    AG --> SNAP["Container tạm mount volume<br/>chỉ đọc → tar + zstd"]
    SNAP --> ENC["Mã hóa bằng key<br/>của environment"]
    ENC --> S3[("Object storage<br/>S3-compatible")]
```

- Persistent volume không bao giờ bị tự động hoàn nguyên hay xóa (spec 8.7). Sao lưu là cách duy nhất để quay lại dữ liệu.
- Database (PostgreSQL, MySQL) nên sao lưu bằng công cụ của nó (`pg_dump`) thay vì chép thư mục volume khi đang chạy. Cho phép cấu hình "lệnh sao lưu" theo service.
- Credential object storage được mã hóa, gửi tới Agent theo từng operation, không ghi xuống đĩa.
- Khôi phục là operation phá hủy (`volume.restore`): cần phân quyền tường minh và nên đi qua Approval Workflow.

## 4. Những gì các phase trước cần giữ để không chặn P2

| P2 cần | Phase trước phải bảo đảm |
|---|---|
| Approval | Lớp `Operator.Run` là điểm duy nhất gửi operation (đã có); state machine dễ thêm trạng thái |
| Automation | `container.run_one_off` dùng chung cho pre-deploy và job định kỳ |
| Data backup | Volume có label `unified-server.*`; không có code path nào tự xóa volume |
| BLUE_GREEN | Tên container và route Traefik đã gắn với release (Phase 2, START_FIRST) |
| Object storage | `builds.build_logs_reference` là tham chiếu, không bắt buộc là PostgreSQL |
