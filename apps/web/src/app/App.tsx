import { Route, Routes } from "react-router";

import { AppShell } from "@/app/AppShell";
import { navigation } from "@/app/navigation";
import { Placeholder } from "@/app/Placeholder";
import { LoginPage } from "@/features/auth/LoginPage";
import { RequireAuth } from "@/features/auth/RequireAuth";
import { SetupPage } from "@/features/auth/SetupPage";
import { NewProjectPage } from "@/features/projects/NewProjectPage";
import { ProjectDetailPage } from "@/features/projects/ProjectDetailPage";
import { ProjectsPage } from "@/features/projects/ProjectsPage";
import { ContainerLogsPage } from "@/features/servers/ContainerLogsPage";
import { NewServerPage } from "@/features/servers/NewServerPage";
import { ServerDetailPage } from "@/features/servers/ServerDetailPage";
import { ServersPage } from "@/features/servers/ServersPage";

// Navigation entries that have real pages; the others show a placeholder.
const implemented = new Set<string>(["/projects", "/servers"]);

export function App() {
  return (
    <Routes>
      <Route path="/login" element={<LoginPage />} />
      <Route path="/setup" element={<SetupPage />} />

      {/* Everything else requires a session. */}
      <Route element={<RequireAuth />}>
        <Route element={<AppShell />}>
          <Route path="/projects" element={<ProjectsPage />} />
          <Route path="/projects/new" element={<NewProjectPage />} />
          <Route path="/projects/:id" element={<ProjectDetailPage />} />
          <Route path="/servers" element={<ServersPage />} />
          <Route path="/servers/new" element={<NewServerPage />} />
          <Route path="/servers/:id" element={<ServerDetailPage />} />
          <Route path="/servers/:id/containers/:container/logs" element={<ContainerLogsPage />} />
          {navigation
            .filter((item) => !implemented.has(item.path))
            .map((item) => (
              <Route key={item.path} path={item.path} element={<Placeholder title={item.label} />} />
            ))}
          <Route path="*" element={<Placeholder title="Not found" />} />
        </Route>
      </Route>
    </Routes>
  );
}
