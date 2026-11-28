import { useState } from "react";

import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { useCan } from "@/features/auth/hooks";
import { ApiError } from "@/lib/api";
import { formatDateTime, formatRelative } from "@/lib/format";
import type { Server } from "./api";
import { Detail, DetailList } from "./DetailList";
import { useRevokeAgent } from "./hooks";
import { InstallAgentPanel } from "./InstallAgentPanel";

/** Agent status of a server: the install flow, or the connected Agent with a revoke action. */
export function AgentSection({ server }: { server: Server }) {
  const canInstall = useCan("agent.install");
  const canRevoke = useCan("agent.revoke");
  const revokeAgent = useRevokeAgent(server.id);
  const [confirming, setConfirming] = useState(false);
  const agent = server.agent;

  if (!agent || agent.revoked_at) {
    return (
      <section className="grid gap-4 rounded-xl border p-4">
        <div>
          <h2 className="font-medium">Agent</h2>
          <p className="mt-1 text-sm text-muted-foreground">
            {agent?.revoked_at
              ? `The agent was revoked ${formatRelative(agent.revoked_at)}. Install it again to reconnect this server.`
              : "No agent has connected yet. Install the agent on the server to manage it."}
          </p>
        </div>
        {canInstall ? (
          <InstallAgentPanel serverId={server.id} />
        ) : (
          <p className="text-sm text-muted-foreground">Ask an administrator to install the agent.</p>
        )}
      </section>
    );
  }

  const revoke = () => revokeAgent.mutate(agent.id, { onSuccess: () => setConfirming(false) });

  return (
    <section className="grid gap-4 rounded-xl border p-4">
      <h2 className="font-medium">Agent</h2>
      <DetailList>
        <Detail label="Version" value={agent.version} />
        <Detail label="Last seen" value={agent.last_seen_at ? formatRelative(agent.last_seen_at) : null} />
        <Detail
          label="Certificate expires"
          value={agent.certificate_expires_at ? formatDateTime(agent.certificate_expires_at) : null}
        />
      </DetailList>

      {canRevoke && (
        <div className="grid gap-3 border-t pt-4">
          <p className="text-sm text-muted-foreground">
            Revoking disconnects the agent immediately and rejects it from then on. Use it if the server is
            compromised or no longer managed.
          </p>
          {revokeAgent.error && (
            <Alert variant="destructive">
              {revokeAgent.error instanceof ApiError
                ? revokeAgent.error.message
                : "Cannot reach the server. Check that the API is running and try again."}
            </Alert>
          )}
          {confirming ? (
            <div className="flex flex-wrap gap-2">
              <Button variant="destructive" disabled={revokeAgent.isPending} onClick={revoke}>
                {revokeAgent.isPending ? "Revoking…" : "Revoke agent"}
              </Button>
              <Button variant="outline" disabled={revokeAgent.isPending} onClick={() => setConfirming(false)}>
                Cancel
              </Button>
            </div>
          ) : (
            <div>
              <Button variant="outline" onClick={() => setConfirming(true)}>
                Revoke agent…
              </Button>
            </div>
          )}
        </div>
      )}
    </section>
  );
}
