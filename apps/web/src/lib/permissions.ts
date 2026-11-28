export type Action =
  | "project.view"
  | "project.create"
  | "project.update"
  | "project.delete"
  | "server.view"
  | "server.create"
  | "server.update"
  | "server.delete"
  | "agent.install"
  | "agent.revoke";

const everyone = ["OWNER", "ADMIN", "DEVELOPER", "OPERATOR", "VIEWER"];
const admins = ["OWNER", "ADMIN"];

// Mirrors the permission matrix in apps/api/internal/iam/iam.go (server and
// agent actions are added there in S1–S4). The UI uses it only to hide
// actions the user cannot perform; the API enforces them.
const permissions: Record<Action, readonly string[]> = {
  "project.view": everyone,
  "project.create": admins,
  "project.update": admins,
  "project.delete": admins,
  "server.view": everyone,
  "server.create": admins,
  "server.update": admins,
  "server.delete": admins,
  "agent.install": admins,
  "agent.revoke": admins,
};

/** Reports whether a user with this organization role may perform action. */
export function can(role: string | undefined, action: Action): boolean {
  return role !== undefined && permissions[action].includes(role);
}
