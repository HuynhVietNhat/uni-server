import { useState } from "react";
import { Link, useNavigate, useParams } from "react-router";

import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { useCan } from "@/features/auth/hooks";
import { ApiError } from "@/lib/api";
import { formatDate } from "@/lib/format";
import { AgentSection } from "./AgentSection";
import { Detail, DetailList } from "./DetailList";
import { RuntimeSection } from "./RuntimeSection";
import { useDeleteServer, useServer, useUpdateServer } from "./hooks";
import { ServerForm } from "./ServerForm";
import { ServerStatusBadge } from "./ServerStatusBadge";

export function ServerDetailPage() {
  const { id = "" } = useParams();
  const navigate = useNavigate();
  const server = useServer(id);
  const updateServer = useUpdateServer(id);
  const deleteServer = useDeleteServer(id);
  const canUpdate = useCan("server.update");
  const canDelete = useCan("server.delete");
  const [editing, setEditing] = useState(false);
  const [confirmingDelete, setConfirmingDelete] = useState(false);

  if (server.isPending) {
    return <p className="text-sm text-muted-foreground">Loading…</p>;
  }
  if (server.isError) {
    const notFound = server.error instanceof ApiError && server.error.status === 404;
    return (
      <div className="grid max-w-3xl gap-4">
        <BackLink />
        <Alert variant="destructive">
          {notFound
            ? "This server does not exist, or you do not have access to it."
            : `Could not load the server: ${server.error.message}`}
        </Alert>
      </div>
    );
  }

  const current = server.data;
  const confirmDelete = () =>
    deleteServer.mutate(undefined, {
      onSuccess: () => navigate("/servers", { replace: true }),
    });

  return (
    <div className="grid max-w-5xl gap-6">
      <div>
        <BackLink />
        {editing ? (
          <div className="mt-4">
            <ServerForm
              defaultValues={{ name: current.name, can_build: current.can_build }}
              submitLabel="Save changes"
              onSubmit={async (values) => {
                await updateServer.mutateAsync(values);
                setEditing(false);
              }}
              onCancel={() => setEditing(false)}
            />
          </div>
        ) : (
          <div className="mt-2 flex items-start justify-between gap-4">
            <div className="min-w-0">
              <div className="flex items-center gap-3">
                <h1 className="truncate text-xl font-semibold">{current.name}</h1>
                <ServerStatusBadge server={current} />
              </div>
              <p className="mt-1 text-sm text-muted-foreground">
                {current.can_build ? "Runs applications and builds images." : "Runs applications."} Added{" "}
                {formatDate(current.created_at)}.
              </p>
            </div>
            {canUpdate && (
              <Button variant="outline" size="sm" onClick={() => setEditing(true)}>
                Edit
              </Button>
            )}
          </div>
        )}
      </div>

      <AgentSection server={current} />

      <RuntimeSection
        serverId={current.id}
        connected={current.status === "ONLINE" && !!current.agent && !current.agent.revoked_at}
      />

      <section className="grid gap-4 rounded-xl border p-4">
        <h2 className="font-medium">Machine</h2>
        <DetailList>
          <Detail label="Hostname" value={current.hostname} />
          <Detail label="IP address" value={current.ip_address} />
          <Detail label="Operating system" value={current.os_name} />
          <Detail label="Architecture" value={current.architecture} />
          <Detail label="Docker" value={current.docker_version} />
        </DetailList>
        {!current.hostname && (
          <p className="text-sm text-muted-foreground">The agent reports these details after it connects.</p>
        )}
      </section>

      {canDelete && (
        <section className="grid gap-3 rounded-xl border border-destructive/40 p-4">
          <div>
            <h2 className="font-medium">Delete server</h2>
            <p className="mt-1 text-sm text-muted-foreground">
              This removes the server from Unified Server. It does not uninstall the agent from the VPS: revoke the
              agent first, then run the install script with --uninstall on the server.
            </p>
          </div>
          {deleteServer.error && <Alert variant="destructive">{deleteErrorMessage(deleteServer.error)}</Alert>}
          {confirmingDelete ? (
            <div className="flex flex-wrap gap-2">
              <Button variant="destructive" disabled={deleteServer.isPending} onClick={confirmDelete}>
                {deleteServer.isPending ? "Deleting…" : `Delete “${current.name}”`}
              </Button>
              <Button variant="outline" disabled={deleteServer.isPending} onClick={() => setConfirmingDelete(false)}>
                Cancel
              </Button>
            </div>
          ) : (
            <div>
              <Button variant="outline" onClick={() => setConfirmingDelete(true)}>
                Delete server…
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
    <Link to="/servers" className="text-sm text-muted-foreground hover:underline">
      ← Servers
    </Link>
  );
}

function deleteErrorMessage(error: Error): string {
  if (error instanceof ApiError && error.code === "SERVER_IN_USE") {
    return "This server is still used, for example by deployment targets or builds. Remove those first.";
  }
  if (error instanceof ApiError) {
    return error.message;
  }
  return "Cannot reach the server. Check that the API is running and try again.";
}
