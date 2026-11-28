import { Link, Navigate, useNavigate } from "react-router";

import { useCan } from "@/features/auth/hooks";
import { useCreateServer } from "./hooks";
import { ServerForm } from "./ServerForm";

export function NewServerPage() {
  const navigate = useNavigate();
  const createServer = useCreateServer();
  const canCreate = useCan("server.create");

  if (!canCreate) {
    return <Navigate to="/servers" replace />;
  }

  return (
    <div className="grid max-w-xl gap-6">
      <div>
        <Link to="/servers" className="text-sm text-muted-foreground hover:underline">
          ← Servers
        </Link>
        <h1 className="mt-2 text-xl font-semibold">Add server</h1>
        <p className="text-sm text-muted-foreground">
          After adding the server you get a one-time command that installs the agent on it.
        </p>
      </div>
      <ServerForm
        submitLabel="Add server"
        onSubmit={async (values) => {
          const server = await createServer.mutateAsync(values);
          navigate(`/servers/${server.id}`, { replace: true });
        }}
        onCancel={() => navigate("/servers")}
      />
    </div>
  );
}
