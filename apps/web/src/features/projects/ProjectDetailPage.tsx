import { useState } from "react";
import { Link, useNavigate, useParams } from "react-router";

import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { useCan } from "@/features/auth/hooks";
import { ApiError } from "@/lib/api";
import { formatDate } from "@/lib/format";
import { useDeleteProject, useProject, useUpdateProject } from "./hooks";
import { ProjectForm } from "./ProjectForm";

export function ProjectDetailPage() {
  const { id = "" } = useParams();
  const navigate = useNavigate();
  const project = useProject(id);
  const updateProject = useUpdateProject(id);
  const deleteProject = useDeleteProject(id);
  const canUpdate = useCan("project.update");
  const canDelete = useCan("project.delete");
  const [editing, setEditing] = useState(false);
  const [confirmingDelete, setConfirmingDelete] = useState(false);

  if (project.isPending) {
    return <p className="text-sm text-muted-foreground">Loading…</p>;
  }
  if (project.isError) {
    const notFound = project.error instanceof ApiError && project.error.status === 404;
    return (
      <div className="grid max-w-2xl gap-4">
        <BackLink />
        <Alert variant="destructive">
          {notFound
            ? "This project does not exist, or you do not have access to it."
            : `Could not load the project: ${project.error.message}`}
        </Alert>
      </div>
    );
  }

  const current = project.data;
  const confirmDelete = () =>
    deleteProject.mutate(undefined, {
      onSuccess: () => navigate("/projects", { replace: true }),
    });

  return (
    <div className="grid max-w-2xl gap-6">
      <div>
        <BackLink />
        {editing ? (
          <div className="mt-4">
            <ProjectForm
              defaultValues={{ name: current.name, description: current.description ?? "" }}
              submitLabel="Save changes"
              onSubmit={async (values) => {
                await updateProject.mutateAsync(values);
                setEditing(false);
              }}
              onCancel={() => setEditing(false)}
            />
          </div>
        ) : (
          <div className="mt-2 flex items-start justify-between gap-4">
            <div className="min-w-0">
              <h1 className="truncate text-xl font-semibold">{current.name}</h1>
              {current.description && <p className="mt-1 text-sm text-muted-foreground">{current.description}</p>}
            </div>
            {canUpdate && (
              <Button variant="outline" size="sm" onClick={() => setEditing(true)}>
                Edit
              </Button>
            )}
          </div>
        )}
      </div>

      <dl className="grid grid-cols-[8rem_1fr] gap-y-2 rounded-xl border p-4 text-sm">
        <dt className="text-muted-foreground">Slug</dt>
        <dd className="font-mono">{current.slug}</dd>
        <dt className="text-muted-foreground">Created</dt>
        <dd>{formatDate(current.created_at)}</dd>
        <dt className="text-muted-foreground">ID</dt>
        <dd className="truncate font-mono text-xs leading-5">{current.id}</dd>
      </dl>

      <section className="rounded-xl border p-4">
        <h2 className="font-medium">Applications</h2>
        <p className="mt-1 text-sm text-muted-foreground">Applications arrive with the deployment features.</p>
      </section>

      {canDelete && (
        <section className="grid gap-3 rounded-xl border border-destructive/40 p-4">
          <div>
            <h2 className="font-medium">Delete project</h2>
            <p className="mt-1 text-sm text-muted-foreground">
              This cannot be undone. A project that still has applications cannot be deleted.
            </p>
          </div>
          {deleteProject.error && <Alert variant="destructive">{deleteErrorMessage(deleteProject.error)}</Alert>}
          {confirmingDelete ? (
            <div className="flex flex-wrap gap-2">
              <Button variant="destructive" disabled={deleteProject.isPending} onClick={confirmDelete}>
                {deleteProject.isPending ? "Deleting…" : `Delete “${current.name}”`}
              </Button>
              <Button variant="outline" disabled={deleteProject.isPending} onClick={() => setConfirmingDelete(false)}>
                Cancel
              </Button>
            </div>
          ) : (
            <div>
              <Button variant="outline" onClick={() => setConfirmingDelete(true)}>
                Delete project…
              </Button>
            </div>
          )}
        </section>
      )}
    </div>
  );
}

function BackLink() {
  return (
    <Link to="/projects" className="text-sm text-muted-foreground hover:underline">
      ← Projects
    </Link>
  );
}

function deleteErrorMessage(error: Error): string {
  if (error instanceof ApiError && error.code === "PROJECT_NOT_EMPTY") {
    return "Delete the project's applications first.";
  }
  if (error instanceof ApiError) {
    return error.message;
  }
  return "Cannot reach the server. Check that the API is running and try again.";
}
