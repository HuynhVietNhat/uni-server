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
  | "agent.revoke"
  | "server.runtime.view"
  | "container.logs.view";

const everyone = ["OWNER", "ADMIN", "DEVELOPER", "OPERATOR", "VIEWER"];
const admins = ["OWNER", "ADMIN"];
// Logs can contain secrets, so Viewers may not read them.
const operators = ["OWNER", "ADMIN", "DEVELOPER", "OPERATOR"];

// Mirrors the permission matrix in apps/api/internal/iam/iam.go. The UI uses
// it only to hide actions the user cannot perform; the API enforces them.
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
  "server.runtime.view": everyone,
  "container.logs.view": operators,
};

/** Reports whether a user with this organization role may perform action. */
export function can(role: string | undefined, action: Action): boolean {
  return role !== undefined && permissions[action].includes(role);
}
