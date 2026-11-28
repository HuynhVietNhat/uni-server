import { Badge } from "@/components/ui/badge";
import type { Server } from "./api";

const statuses = {
  PENDING: { label: "Pending", tone: "warning" },
  ONLINE: { label: "Online", tone: "success" },
  OFFLINE: { label: "Offline", tone: "danger" },
} as const;

export function ServerStatusBadge({ server }: { server: Server }) {
  if (server.agent?.revoked_at) {
    return (
      <Badge tone="neutral" dot>
        Revoked
      </Badge>
    );
  }
  const { label, tone } = statuses[server.status];
  return (
    <Badge tone={tone} dot>
      {label}
    </Badge>
  );
}
