/** Main navigation (spec 13.1). */
export const navigation = [
  { path: "/", label: "Overview" },
  { path: "/projects", label: "Projects" },
  { path: "/servers", label: "Servers" },
  { path: "/deployments", label: "Deployments" },
  { path: "/registries", label: "Registries" },
  { path: "/integrations", label: "Integrations" },
  { path: "/access", label: "Team & Access" },
  { path: "/settings", label: "Settings" },
] as const;
