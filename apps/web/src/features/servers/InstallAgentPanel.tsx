import { CopyButton } from "@/components/copy-button";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { ApiError } from "@/lib/api";
import { formatRelative } from "@/lib/format";
import { useCreateInstallCommand } from "./hooks";
import { LocalTunnelGuide, loopbackInstallUrl } from "./LocalTunnelGuide";

/**
 * Generates the one-time install command (spec 15.3) and shows the Docker
 * privilege warning required by spec 12.6 next to it.
 */
export function InstallAgentPanel({ serverId }: { serverId: string }) {
  const installCommand = useCreateInstallCommand(serverId);
  const result = installCommand.data;
  // A command pointing at localhost needs a tunnel to work on a remote server.
  const installUrl = result ? loopbackInstallUrl(result.command) : null;

  return (
    <div className="grid gap-4">
      <Alert variant="warning">
        <strong>The agent gets root-equivalent control of this server.</strong> It uses the Docker socket, which can
        start privileged containers and read any file on the host. Install it only on servers that Unified Server
        should manage.
      </Alert>

      <div className="text-sm">
        <p className="font-medium">Requirements</p>
        <ul className="mt-1 list-disc pl-5 text-muted-foreground">
          <li>Linux with systemd (Ubuntu 22.04/24.04, Debian 12), amd64 or arm64</li>
          <li>Docker Engine 24 or later with the Compose plugin</li>
          <li>Outbound HTTPS to this Control Plane; no inbound port is needed</li>
        </ul>
      </div>

      {result ? (
        <div className="grid gap-4">
          {installUrl && <LocalTunnelGuide installUrl={installUrl} />}
          <div className="grid gap-2">
            <p className="text-sm font-medium">
              {installUrl
                ? "2. On the server, run this command as a user with sudo:"
                : "Run this command on the server, as a user with sudo:"}
            </p>
            <div className="flex items-start gap-2">
              <pre className="min-w-0 flex-1 overflow-x-auto rounded-md bg-muted p-3 font-mono text-xs">
                <code>{result.command}</code>
              </pre>
              <CopyButton text={result.command} />
            </div>
            <p className="text-xs text-muted-foreground">
              The command contains a one-time token that expires {formatRelative(result.expires_at)}. It is shown
              only once; generate a new command if you lose it. This page updates when the agent connects.
            </p>
          </div>
        </div>
      ) : (
        <div className="grid justify-items-start gap-3">
          {installCommand.error && (
            <Alert variant="destructive">
              {installCommand.error instanceof ApiError
                ? installCommand.error.message
                : "Cannot reach the server. Check that the API is running and try again."}
            </Alert>
          )}
          <Button onClick={() => installCommand.mutate()} disabled={installCommand.isPending}>
            {installCommand.isPending ? "Generating…" : "Generate install command"}
          </Button>
        </div>
      )}
    </div>
  );
}
