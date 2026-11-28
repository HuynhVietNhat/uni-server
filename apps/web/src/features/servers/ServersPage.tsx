import { Link, useNavigate, useSearchParams } from "react-router";

import { Alert } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { useCan } from "@/features/auth/hooks";
import { formatRelative } from "@/lib/format";
import { isMockApi, type Server } from "./api";
import { SERVER_PAGE_SIZE, useServers } from "./hooks";
import { ServerStatusBadge } from "./ServerStatusBadge";

export function ServersPage() {
  const navigate = useNavigate();
  const [searchParams, setSearchParams] = useSearchParams();
  const page = Math.max(1, Math.floor(Number(searchParams.get("page"))) || 1);
  const servers = useServers((page - 1) * SERVER_PAGE_SIZE);
  const canCreate = useCan("server.create");

  const goToPage = (next: number) => setSearchParams(next > 1 ? { page: String(next) } : {});

  return (
    <div className="grid max-w-4xl gap-6">
      <div className="flex items-center justify-between gap-4">
        <div>
          <h1 className="text-xl font-semibold">Servers</h1>
          <p className="text-sm text-muted-foreground">VPS managed through the Unified Server agent.</p>
        </div>
        {canCreate && <Button onClick={() => navigate("/servers/new")}>Add server</Button>}
      </div>

      {isMockApi && (
        <Alert variant="warning">
          Mock API: server data lives in this browser tab and is lost on reload (VITE_MOCK_API=true).
        </Alert>
      )}

      {servers.isPending && <p className="text-sm text-muted-foreground">Loading…</p>}

      {servers.isError && <Alert variant="destructive">Could not load servers: {servers.error.message}</Alert>}

      {servers.isSuccess && servers.data.data.length === 0 && (
        <div className="rounded-xl border border-dashed p-10 text-center">
          <p className="font-medium">No servers yet</p>
          <p className="mt-1 text-sm text-muted-foreground">
            {canCreate
              ? "Add a server, then install the agent on it. The server only needs outbound HTTPS."
              : "Ask an administrator to add a server."}
          </p>
        </div>
      )}

      {servers.isSuccess && servers.data.data.length > 0 && (
        <ul className="divide-y rounded-xl border">
          {servers.data.data.map((server) => (
            <li key={server.id}>
              <Link
                to={`/servers/${server.id}`}
                className="grid grid-cols-[1fr_auto] items-center gap-4 px-4 py-3 hover:bg-accent sm:grid-cols-[1fr_7rem_10rem]"
              >
                <div className="min-w-0">
                  <div className="flex items-center gap-2">
                    <span className="truncate font-medium">{server.name}</span>
                    {server.can_build && <Badge>Builder</Badge>}
                  </div>
                  <div className="truncate text-sm text-muted-foreground">{machineSummary(server)}</div>
                </div>
                <div>
                  <ServerStatusBadge server={server} />
                </div>
                <div className="hidden text-right text-xs text-muted-foreground sm:block">
                  {server.agent?.last_seen_at ? `Seen ${formatRelative(server.agent.last_seen_at)}` : "Never connected"}
                </div>
              </Link>
            </li>
          ))}
        </ul>
      )}

      {servers.isSuccess && (page > 1 || servers.data.meta.has_more) && (
        <div className="flex items-center justify-end gap-2">
          <Button variant="outline" size="sm" disabled={page === 1} onClick={() => goToPage(page - 1)}>
            Previous
          </Button>
          <span className="text-sm text-muted-foreground">Page {page}</span>
          <Button variant="outline" size="sm" disabled={!servers.data.meta.has_more} onClick={() => goToPage(page + 1)}>
            Next
          </Button>
        </div>
      )}
    </div>
  );
}

function machineSummary(server: Server): string {
  const parts = [server.hostname, server.os_name, server.architecture].filter(Boolean);
  return parts.length > 0 ? parts.join(" · ") : "Waiting for the agent to connect";
}
