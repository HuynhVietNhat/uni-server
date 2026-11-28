import { ApiError } from "@/lib/api";
import type { InstallCommand, Server, ServerInput, ServersApi } from "./api";

// In-memory stand-in for the server API, enabled with VITE_MOCK_API=true.
// Data is lost on reload. An Agent "connects" 8 seconds after an install
// command is generated, so the whole flow can be tried without a VPS.

const AGENT_CONNECT_DELAY_MS = 8_000;

const servers: Server[] = [];
const pendingInstalls = new Map<string, number>(); // server ID -> time the Agent connects

const delay = (ms = 250) => new Promise((resolve) => setTimeout(resolve, ms));
const now = () => new Date().toISOString();

function simulateAgent(server: Server) {
  const connectAt = pendingInstalls.get(server.id);
  if (connectAt === undefined || Date.now() < connectAt) {
    return;
  }
  pendingInstalls.delete(server.id);
  server.status = "ONLINE";
  server.hostname = `${server.name.toLowerCase().replace(/[^a-z0-9]+/g, "-")}.example.internal`;
  server.ip_address = "203.0.113.10";
  server.os_name = "Ubuntu 24.04 LTS";
  server.architecture = "amd64";
  server.docker_version = "27.3.1";
  server.agent = {
    id: crypto.randomUUID(),
    version: "0.1.0-dev",
    last_seen_at: now(),
    certificate_expires_at: new Date(Date.now() + 30 * 86_400_000).toISOString(),
    revoked_at: null,
  };
}

function find(id: string): Server {
  const server = servers.find((s) => s.id === id);
  if (!server) {
    throw new ApiError(404, "SERVER_NOT_FOUND", "Server not found");
  }
  simulateAgent(server);
  if (server.status === "ONLINE" && server.agent) {
    server.agent.last_seen_at = now();
  }
  return server;
}

function validateName(name: string | undefined) {
  if (name !== undefined && name.trim() === "") {
    throw new ApiError(422, "VALIDATION_FAILED", "Some fields are invalid", { fields: { name: "is required" } });
  }
}

export const mockServersApi: ServersApi = {
  async listServers(limit, offset) {
    await delay();
    servers.forEach(simulateAgent);
    const sorted = [...servers].sort((a, b) => a.name.localeCompare(b.name));
    return {
      data: structuredClone(sorted.slice(offset, offset + limit)),
      meta: { limit, offset, has_more: offset + limit < sorted.length },
    };
  },

  async getServer(id) {
    await delay();
    return structuredClone(find(id));
  },

  async createServer(input: ServerInput) {
    await delay();
    validateName(input.name);
    const server: Server = {
      id: crypto.randomUUID(),
      name: input.name.trim(),
      status: "PENDING",
      can_build: input.can_build,
      hostname: null,
      ip_address: null,
      os_name: null,
      architecture: null,
      docker_version: null,
      agent: null,
      created_at: now(),
      updated_at: now(),
    };
    servers.push(server);
    return structuredClone(server);
  },

  async updateServer(id, input) {
    await delay();
    validateName(input.name);
    const server = find(id);
    if (input.name !== undefined) {
      server.name = input.name.trim();
    }
    if (input.can_build !== undefined) {
      server.can_build = input.can_build;
    }
    server.updated_at = now();
    return structuredClone(server);
  },

  async deleteServer(id) {
    await delay();
    find(id);
    servers.splice(
      servers.findIndex((s) => s.id === id),
      1,
    );
    pendingInstalls.delete(id);
  },

  async createInstallCommand(id): Promise<InstallCommand> {
    await delay();
    const server = find(id);
    const token = Array.from(crypto.getRandomValues(new Uint8Array(24)), (b) => b.toString(16).padStart(2, "0")).join("");
    pendingInstalls.set(server.id, Date.now() + AGENT_CONNECT_DELAY_MS);
    return {
      command: `curl -fsSL ${window.location.origin}/agent/v1/install.sh | sudo UNIFIED_TOKEN=${token} sh`,
      expires_at: new Date(Date.now() + 3_600_000).toISOString(),
    };
  },

  async revokeAgent(agentId) {
    await delay();
    const server = servers.find((s) => s.agent?.id === agentId);
    if (!server?.agent) {
      throw new ApiError(404, "AGENT_NOT_FOUND", "Agent not found");
    }
    server.agent.revoked_at = now();
    server.status = "OFFLINE";
  },
};
