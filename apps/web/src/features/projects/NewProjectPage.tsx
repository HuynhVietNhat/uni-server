import { Link, Navigate, useNavigate } from "react-router";

import { useCan } from "@/features/auth/hooks";
import { useCreateProject } from "./hooks";
import { ProjectForm } from "./ProjectForm";

export function NewProjectPage() {
  const navigate = useNavigate();
  const createProject = useCreateProject();
  const canCreate = useCan("project.create");

  if (!canCreate) {
    return <Navigate to="/projects" replace />;
  }

  return (
    <div className="grid max-w-xl gap-6">
      <div>
        <Link to="/projects" className="text-sm text-muted-foreground hover:underline">
          ← Projects
        </Link>
        <h1 className="mt-2 text-xl font-semibold">New project</h1>
        <p className="text-sm text-muted-foreground">
          The project&apos;s URL slug is created from its name and stays the same after a rename.
        </p>
      </div>
      <ProjectForm
        submitLabel="Create project"
        onSubmit={async (values) => {
          const project = await createProject.mutateAsync(values);
          navigate(`/projects/${project.id}`, { replace: true });
        }}
        onCancel={() => navigate("/projects")}
      />
    </div>
  );
}
