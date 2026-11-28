import { Link, useNavigate, useSearchParams } from "react-router";

import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { useCan } from "@/features/auth/hooks";
import { formatDate } from "@/lib/format";
import { PAGE_SIZE, useProjects } from "./hooks";

export function ProjectsPage() {
  const navigate = useNavigate();
  const [searchParams, setSearchParams] = useSearchParams();
  const page = Math.max(1, Math.floor(Number(searchParams.get("page"))) || 1);
  const projects = useProjects((page - 1) * PAGE_SIZE);
  const canCreate = useCan("project.create");

  const goToPage = (next: number) => setSearchParams(next > 1 ? { page: String(next) } : {});

  return (
    <div className="grid max-w-4xl gap-6">
      <div className="flex items-center justify-between gap-4">
        <div>
          <h1 className="text-xl font-semibold">Projects</h1>
          <p className="text-sm text-muted-foreground">Projects group the applications you deploy.</p>
        </div>
        {canCreate && <Button onClick={() => navigate("/projects/new")}>New project</Button>}
      </div>

      {projects.isPending && <p className="text-sm text-muted-foreground">Loading…</p>}

      {projects.isError && (
        <Alert variant="destructive">Could not load projects: {projects.error.message}</Alert>
      )}

      {projects.isSuccess && projects.data.data.length === 0 && (
        <div className="rounded-xl border border-dashed p-10 text-center">
          <p className="font-medium">No projects yet</p>
          <p className="mt-1 text-sm text-muted-foreground">
            {canCreate
              ? "Create a project to start deploying applications."
              : "Ask an administrator to create a project."}
          </p>
        </div>
      )}

      {projects.isSuccess && projects.data.data.length > 0 && (
        <ul className="divide-y rounded-xl border">
          {projects.data.data.map((project) => (
            <li key={project.id}>
              <Link
                to={`/projects/${project.id}`}
                className="flex items-center justify-between gap-4 px-4 py-3 hover:bg-accent"
              >
                <div className="min-w-0">
                  <div className="truncate font-medium">{project.name}</div>
                  <div className="truncate text-sm text-muted-foreground">{project.description ?? project.slug}</div>
                </div>
                <div className="shrink-0 text-xs text-muted-foreground">{formatDate(project.created_at)}</div>
              </Link>
            </li>
          ))}
        </ul>
      )}

      {projects.isSuccess && (page > 1 || projects.data.meta.has_more) && (
        <div className="flex items-center justify-end gap-2">
          <Button variant="outline" size="sm" disabled={page === 1} onClick={() => goToPage(page - 1)}>
            Previous
          </Button>
          <span className="text-sm text-muted-foreground">Page {page}</span>
          <Button
            variant="outline"
            size="sm"
            disabled={!projects.data.meta.has_more}
            onClick={() => goToPage(page + 1)}
          >
            Next
          </Button>
        </div>
      )}
    </div>
  );
}
