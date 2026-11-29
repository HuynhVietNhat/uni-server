import { api, apiWithMeta, type PageMeta } from "@/lib/api";
import { mockServersApi } from "./mock";

// API contract for servers and agents (spec 6.2, 6.3), implemented by
// apps/api/internal/server and apps/api/internal/agent. Machine fields and
// `agent` are reported by the Agent.

export type ServerStatus = "PENDING" | "ONLINE" | "OFFLINE";

export type AgentInfo = {
  id: string;
  version: string | null;
  last_seen_at: string | null;
  certificate_expires_at: string | null;
  revoked_at: string | null;
};

export type Server = {
  id: string;
  name: string;
  status: ServerStatus;
  can_build: boolean;
  hostname: string | null;
  ip_address: string | null;
  os_name: string | null;
  architecture: string | null;
  docker_version: string | null;
  agent: AgentInfo | null;
  created_at: string;
  updated_at: string;
};

export type ServerInput = { name: string; can_build: boolean };

/** Returned once by POST /servers/:id/install-agent; the command embeds a one-time token. */
export type InstallCommand = { command: string; expires_at: string };

export type ServersApi = {
  listServers(limit: number, offset: number): Promise<{ data: Server[]; meta: PageMeta }>;
  getServer(id: string): Promise<Server>;
  createServer(input: ServerInput): Promise<Server>;
  updateServer(id: string, input: Partial<ServerInput>): Promise<Server>;
  deleteServer(id: string): Promise<void>;
  createInstallCommand(id: string): Promise<InstallCommand>;
  revokeAgent(agentId: string): Promise<void>;
};

const serverPath = (id: string) => `/servers/${encodeURIComponent(id)}`;

const httpServersApi: ServersApi = {
  listServers: (limit, offset) => apiWithMeta<Server[], PageMeta>("GET", `/servers?limit=${limit}&offset=${offset}`),
  getServer: (id) => api<Server>("GET", serverPath(id)),
  createServer: (input) => api<Server>("POST", "/servers", input),
  updateServer: (id, input) => api<Server>("PATCH", serverPath(id), input),
  deleteServer: (id) => api<void>("DELETE", serverPath(id)),
  createInstallCommand: (id) => api<InstallCommand>("POST", `${serverPath(id)}/install-agent`),
  revokeAgent: (agentId) => api<void>("POST", `/agents/${encodeURIComponent(agentId)}/revoke`),
};

/**
 * True when VITE_MOCK_API=true: server endpoints are served from browser
 * memory, for working on the UI without the backend.
 */
export const isMockApi = import.meta.env.VITE_MOCK_API === "true";

export const serversApi: ServersApi = isMockApi ? mockServersApi : httpServersApi;
