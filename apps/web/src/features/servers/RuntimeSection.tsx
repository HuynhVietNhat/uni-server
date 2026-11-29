import { useMemo, useState } from "react";
import { Link } from "react-router";

import { Alert } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { useCan } from "@/features/auth/hooks";
import { ApiError } from "@/lib/api";
import { cn } from "@/lib/utils";
import { Detail, DetailList } from "./DetailList";
import {
  formatBytes,
  uniquePorts,
  useContainers,
  useDockerInfo,
  useNetworks,
  type Container,
} from "./runtime";

type Tab = "containers" | "networks" | "docker";

const tabs: { id: Tab; label: string }[] = [
  { id: "containers", label: "Containers" },
  { id: "networks", label: "Networks" },
  { id: "docker", label: "Docker" },
];

/**
 * Live Docker state of a server, read from its Agent. Shown only while the
 * Agent is connected: an offline server has no state to read.
 */
export function RuntimeSection({ serverId, connected }: { serverId: string; connected: boolean }) {
  const [tab, setTab] = useState<Tab>("containers");

  return (
    <section className="grid gap-4 rounded-xl border p-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h2 className="font-medium">Runtime</h2>
        <div role="tablist" aria-label="Runtime" className="flex gap-1 rounded-lg bg-muted p-1">
          {tabs.map((t) => (
            <button
              key={t.id}
              role="tab"
              type="button"
              aria-selected={tab === t.id}
              onClick={() => setTab(t.id)}
              className={cn(
                "rounded-md px-3 py-1 text-sm font-medium transition-colors",
                tab === t.id ? "bg-background shadow-xs" : "text-muted-foreground hover:text-foreground",
              )}
            >
              {t.label}
            </button>
          ))}
        </div>
      </div>

      {!connected ? (
        <p className="text-sm text-muted-foreground">
          The agent is not connected. Containers, logs, and networks appear here while it is online.
        </p>
      ) : (
        <div role="tabpanel">
          {tab === "containers" && <ContainersPanel serverId={serverId} />}
          {tab === "networks" && <NetworksPanel serverId={serverId} />}
          {tab === "docker" && <DockerPanel serverId={serverId} />}
        </div>
      )}
    </section>
  );
}

function ContainersPanel({ serverId }: { serverId: string }) {
  const containers = useContainers(serverId, true);
  const canViewLogs = useCan("container.logs.view");
  const [query, setQuery] = useState("");
  const [showStopped, setShowStopped] = useState(true);

  const visible = useMemo(() => {
    const q = query.trim().toLowerCase();
    return (containers.data ?? []).filter(
      (c) =>
        (showStopped || c.state === "running") &&
        (q === "" ||
          [c.name, c.image, c.compose_project, c.compose_service].some((v) => v?.toLowerCase().includes(q))),
    );
  }, [containers.data, query, showStopped]);

  if (containers.isPending) {
    return <p className="text-sm text-muted-foreground">Loading containers…</p>;
  }
  if (containers.isError) {
    return <RuntimeError error={containers.error} onRetry={() => void containers.refetch()} />;
  }

  const all = containers.data;
  const running = all.filter((c) => c.state === "running").length;

  return (
    <div className="grid gap-3">
      <div className="flex flex-wrap items-center gap-3">
        <Input
          aria-label="Filter containers"
          placeholder="Filter by name, image, or project"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          className="h-8 max-w-xs"
        />
        <label className="flex items-center gap-2 text-sm">
          <input type="checkbox" checked={showStopped} onChange={(e) => setShowStopped(e.target.checked)} />
          Show stopped
        </label>
        <span className="ml-auto text-sm text-muted-foreground">
          {running} running · {all.length} total
        </span>
      </div>

      {visible.length === 0 ? (
        <p className="rounded-lg border border-dashed p-6 text-center text-sm text-muted-foreground">
          {all.length === 0 ? "No containers on this server." : "No containers match the filter."}
        </p>
      ) : (
        <div className="overflow-x-auto rounded-lg border">
          <table className="w-full text-sm">
            <thead className="bg-muted/50 text-left text-xs text-muted-foreground">
              <tr>
                <th className="px-3 py-2 font-medium">Name</th>
                <th className="px-3 py-2 font-medium">Image</th>
                <th className="px-3 py-2 font-medium">Status</th>
                <th className="px-3 py-2 font-medium">Ports</th>
                <th className="px-3 py-2 font-medium">
                  <span className="sr-only">Actions</span>
                </th>
              </tr>
            </thead>
            <tbody className="divide-y">
              {visible.map((c) => (
                <ContainerRow key={c.id} serverId={serverId} container={c} canViewLogs={canViewLogs} />
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}

function ContainerRow({
  serverId,
  container: c,
  canViewLogs,
}: {
  serverId: string;
  container: Container;
  canViewLogs: boolean;
}) {
  const ports = uniquePorts(c.ports);
  return (
    <tr className="align-top">
      <td className="px-3 py-2">
        <div className="font-medium">{c.name}</div>
        <div className="font-mono text-xs text-muted-foreground">
          {c.id.slice(0, 12)}
          {c.compose_project && ` · ${c.compose_project}/${c.compose_service ?? ""}`}
        </div>
      </td>
      <td className="max-w-56 px-3 py-2">
        <div className="truncate font-mono text-xs" title={c.image}>
          {c.image}
        </div>
      </td>
      <td className="px-3 py-2">
        <ContainerStateBadge state={c.state} status={c.status} />
        <div className="mt-1 text-xs text-muted-foreground">{c.status}</div>
      </td>
      <td className="px-3 py-2 font-mono text-xs">
        {ports.length === 0 ? <span className="text-muted-foreground">—</span> : ports.map((p) => <div key={p}>{p}</div>)}
      </td>
      <td className="px-3 py-2 text-right">
        {canViewLogs && (
          <Link
            to={`/servers/${serverId}/containers/${encodeURIComponent(c.name || c.id)}/logs`}
            className="text-sm font-medium hover:underline"
          >
            Logs
          </Link>
        )}
      </td>
    </tr>
  );
}

const stateTones: Record<string, "success" | "warning" | "danger" | "neutral"> = {
  running: "success",
  restarting: "warning",
  paused: "warning",
  created: "neutral",
  exited: "neutral",
  dead: "danger",
  removing: "warning",
};

export function ContainerStateBadge({ state, status }: { state: string; status?: string }) {
  const unhealthy = status?.includes("(unhealthy)");
  const tone = unhealthy ? "danger" : (stateTones[state] ?? "neutral");
  const label = unhealthy ? "unhealthy" : state;
  return (
    <Badge tone={tone} dot>
      {label}
    </Badge>
  );
}

function NetworksPanel({ serverId }: { serverId: string }) {
  const networks = useNetworks(serverId, true);

  if (networks.isPending) {
    return <p className="text-sm text-muted-foreground">Loading networks…</p>;
  }
  if (networks.isError) {
    return <RuntimeError error={networks.error} onRetry={() => void networks.refetch()} />;
  }

  return (
    <div className="overflow-x-auto rounded-lg border">
      <table className="w-full text-sm">
        <thead className="bg-muted/50 text-left text-xs text-muted-foreground">
          <tr>
            <th className="px-3 py-2 font-medium">Name</th>
            <th className="px-3 py-2 font-medium">Driver</th>
            <th className="px-3 py-2 font-medium">Subnet</th>
            <th className="px-3 py-2 font-medium">Containers</th>
          </tr>
        </thead>
        <tbody className="divide-y">
          {networks.data.map((n) => (
            <tr key={n.id} className="align-top">
              <td className="px-3 py-2">
                <div className="font-medium">{n.name}</div>
                <div className="mt-0.5 flex gap-1">
                  {n.internal && <Badge>internal</Badge>}
                  {n.scope !== "local" && <Badge>{n.scope}</Badge>}
                </div>
              </td>
              <td className="px-3 py-2">{n.driver}</td>
              <td className="px-3 py-2 font-mono text-xs">
                {n.subnets.length === 0 ? <span className="text-muted-foreground">—</span> : n.subnets.join(", ")}
              </td>
              <td className="px-3 py-2 text-xs">
                {n.containers.length === 0 ? (
                  <span className="text-muted-foreground">none</span>
                ) : (
                  n.containers.join(", ")
                )}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function DockerPanel({ serverId }: { serverId: string }) {
  const info = useDockerInfo(serverId, true);

  if (info.isPending) {
    return <p className="text-sm text-muted-foreground">Loading…</p>;
  }
  if (info.isError) {
    return <RuntimeError error={info.error} onRetry={() => void info.refetch()} />;
  }

  const d = info.data;
  return (
    <DetailList>
      <Detail label="Docker Engine" value={`${d.server_version} (API ${d.api_version})`} />
      <Detail label="Operating system" value={d.operating_system} />
      <Detail label="Kernel" value={d.kernel_version} />
      <Detail label="CPUs · Memory" value={`${d.cpus} · ${formatBytes(d.memory_bytes)}`} />
      <Detail label="Storage driver" value={d.storage_driver} />
      <Detail label="Cgroup version" value={d.cgroup_version} />
      <Detail
        label="Containers"
        value={`${d.containers_running} running, ${d.containers_paused} paused, ${d.containers_stopped} stopped`}
      />
      <Detail label="Images" value={String(d.images)} />
    </DetailList>
  );
}

/** Explains why the Agent could not answer, and offers a retry. */
export function RuntimeError({ error, onRetry }: { error: Error; onRetry: () => void }) {
  return (
    <Alert variant="destructive">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <span>{runtimeErrorMessage(error)}</span>
        <Button variant="outline" size="sm" onClick={onRetry}>
          Retry
        </Button>
      </div>
    </Alert>
  );
}

export function runtimeErrorMessage(error: Error): string {
  if (!(error instanceof ApiError)) {
    return "Cannot reach the Control Plane. Check that the API is running.";
  }
  switch (error.code) {
    case "AGENT_OFFLINE":
      return "The agent is not connected, so the server's state cannot be read.";
    case "AGENT_TIMEOUT":
      return "The agent did not answer in time. The server may be under heavy load.";
    case "AGENT_OUTDATED":
      return "The agent on this server is too old for this view. Upgrade it with the install script and --upgrade.";
    case "DOCKER_UNAVAILABLE":
      return "The agent is connected but cannot reach Docker on the server. Check that the Docker daemon is running.";
    case "CONTAINER_NOT_FOUND":
      return "This container no longer exists.";
    case "FORBIDDEN":
      return "You do not have permission to view this.";
  }
  return error.message;
}
