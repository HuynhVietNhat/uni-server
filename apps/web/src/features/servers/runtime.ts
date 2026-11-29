import { keepPreviousData, useQuery } from "@tanstack/react-query";

import { api } from "@/lib/api";

// Docker state of a server, read live from its Agent (GET /servers/:id/runtime,
// /containers, /containers/:c/logs, /networks). Types mirror
// packages/protocol/docker.go.

export type DockerInfo = {
  server_version: string;
  api_version: string;
  operating_system: string;
  kernel_version: string;
  architecture: string;
  cpus: number;
  memory_bytes: number;
  storage_driver: string;
  cgroup_version: string;
  containers: number;
  containers_running: number;
  containers_paused: number;
  containers_stopped: number;
  images: number;
};

export type ContainerPort = { private_port: number; public_port?: number; ip?: string; type: string };

export type Container = {
  id: string;
  name: string;
  image: string;
  image_id: string;
  command: string;
  state: string;
  status: string;
  created_at: string;
  ports: ContainerPort[];
  networks: string[];
  compose_project?: string;
  compose_service?: string;
  labels?: Record<string, string>;
};

export type LogLine = { stream: "stdout" | "stderr"; time: string; text: string };
export type ContainerLogs = { lines: LogLine[]; truncated: boolean };

export type Network = {
  id: string;
  name: string;
  driver: string;
  scope: string;
  internal: boolean;
  attachable: boolean;
  subnets: string[];
  containers: string[];
  created_at: string;
};

const base = (serverId: string) => `/servers/${encodeURIComponent(serverId)}`;

export const runtimeKeys = {
  info: (id: string) => ["servers", id, "runtime"] as const,
  containers: (id: string) => ["servers", id, "containers"] as const,
  logs: (id: string, container: string, tail: number) => ["servers", id, "logs", container, tail] as const,
  networks: (id: string) => ["servers", id, "networks"] as const,
};

// Reads go to the Agent on every request, so they are not retried on error
// (an offline agent answers immediately with AGENT_OFFLINE).
const liveQuery = { retry: false, staleTime: 5_000 } as const;

export function useDockerInfo(serverId: string, enabled: boolean) {
  return useQuery({
    queryKey: runtimeKeys.info(serverId),
    queryFn: () => api<DockerInfo>("GET", `${base(serverId)}/runtime`),
    enabled,
    ...liveQuery,
  });
}

export function useContainers(serverId: string, enabled: boolean) {
  return useQuery({
    queryKey: runtimeKeys.containers(serverId),
    queryFn: async () =>
      (await api<{ containers: Container[] }>("GET", `${base(serverId)}/containers?all=true`)).containers,
    enabled,
    refetchInterval: 10_000,
    ...liveQuery,
  });
}

export function useNetworks(serverId: string, enabled: boolean) {
  return useQuery({
    queryKey: runtimeKeys.networks(serverId),
    queryFn: async () => (await api<{ networks: Network[] }>("GET", `${base(serverId)}/networks`)).networks,
    enabled,
    ...liveQuery,
  });
}

export function useContainerLogs(serverId: string, container: string, tail: number, follow: boolean) {
  return useQuery({
    queryKey: runtimeKeys.logs(serverId, container, tail),
    queryFn: () =>
      api<ContainerLogs>(
        "GET",
        `${base(serverId)}/containers/${encodeURIComponent(container)}/logs?tail=${tail}`,
      ),
    refetchInterval: follow ? 3_000 : false,
    placeholderData: keepPreviousData,
    ...liveQuery,
  });
}

/** Formats a port as Docker does: 0.0.0.0:8080->80/tcp, or 80/tcp when not published. */
export function formatPort(p: ContainerPort): string {
  const inner = `${p.private_port}/${p.type}`;
  if (!p.public_port) {
    return inner;
  }
  const host = p.ip && p.ip !== "0.0.0.0" && p.ip !== "::" ? `${p.ip}:` : "";
  return `${host}${p.public_port}→${inner}`;
}

/** Ports without the duplicate IPv4/IPv6 entries Docker lists for each published port. */
export function uniquePorts(ports: ContainerPort[]): string[] {
  return [...new Set(ports.map(formatPort))].sort();
}

export function formatBytes(bytes: number): string {
  const units = ["B", "KB", "MB", "GB", "TB"];
  let value = bytes;
  let unit = 0;
  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024;
    unit++;
  }
  return `${value.toFixed(value >= 10 || unit === 0 ? 0 : 1)} ${units[unit]}`;
}

// Matches ANSI escape sequences (colors, cursor movement) in log output.
// eslint-disable-next-line no-control-regex
const ansiPattern = /\x1b\[[0-9;?]*[ -/]*[@-~]|\x1b[@-Z\\-_]/g;

/** Removes ANSI escape sequences so log lines render as plain text. */
export function stripAnsi(text: string): string {
  return text.replace(ansiPattern, "");
}
