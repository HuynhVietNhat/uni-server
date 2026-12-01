import { useId, useState } from "react";

import { CopyButton } from "@/components/copy-button";
import { Alert } from "@/components/ui/alert";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";

// Agent Gateway port of the local stack (UNIFIED_GATEWAY_ADDR in
// docker-compose.yml, and `make run-api`). The install command does not carry
// it: the gateway URL is embedded in install.sh. Change both together.
const GATEWAY_PORT = "8443";

const placeholderDestination = "root@SERVER_IP";
// An SSH destination such as root@203.0.113.10 or an ~/.ssh/config alias.
// Anything else is not put into the command.
const destinationPattern = /^[\w.@:[\]-]+$/;

/**
 * Returns the install script URL of an install command when it points at a
 * loopback address, which a remote server cannot reach.
 */
export function loopbackInstallUrl(command: string): URL | null {
  const match = command.match(/https?:\/\/\S+/);
  if (!match) return null;
  try {
    const url = new URL(match[0]);
    const host = url.hostname;
    const loopback = host === "localhost" || host.endsWith(".localhost") || host.startsWith("127.") || host === "[::1]";
    return loopback ? url : null;
  } catch {
    return null;
  }
}

/**
 * Explains how to connect a remote server to a Control Plane that runs on
 * this machine: a reverse SSH tunnel makes the server's localhost ports reach
 * the Control Plane (install script and binaries) and the Agent Gateway.
 */
export function LocalTunnelGuide({ installUrl }: { installUrl: URL }) {
  const inputId = useId();
  const [destination, setDestination] = useState("");

  const port = installUrl.port || (installUrl.protocol === "https:" ? "443" : "80");
  const trimmed = destination.trim();
  const invalid = trimmed !== "" && !destinationPattern.test(trimmed);
  const tunnel = [
    "ssh -N -o ExitOnForwardFailure=yes -o ServerAliveInterval=30",
    `-R ${port}:localhost:${port}`,
    `-R ${GATEWAY_PORT}:localhost:${GATEWAY_PORT}`,
    trimmed === "" || invalid ? placeholderDestination : trimmed,
  ].join(" ");

  return (
    <div className="grid gap-4">
      <Alert>
        <strong>This Control Plane runs on localhost.</strong> A remote server cannot reach {installUrl.host}{" "}
        directly. Open a reverse SSH tunnel from this machine first: through it, the server reaches ports {port} and{" "}
        {GATEWAY_PORT} on this machine.
      </Alert>

      <div className="grid gap-2">
        <p className="text-sm font-medium">1. On this machine, open the tunnel and keep it running:</p>
        <div className="grid gap-1.5">
          <Label htmlFor={inputId} className="text-xs text-muted-foreground">
            Server SSH login
          </Label>
          <Input
            id={inputId}
            value={destination}
            onChange={(event) => setDestination(event.target.value)}
            placeholder="root@203.0.113.10"
            autoComplete="off"
            spellCheck={false}
            aria-invalid={invalid}
            className="max-w-sm font-mono"
          />
          {invalid && (
            <p className="text-xs text-destructive">Use user@host or a host alias from your SSH config.</p>
          )}
        </div>
        <div className="flex items-start gap-2">
          <pre className="min-w-0 flex-1 overflow-x-auto rounded-md bg-muted p-3 font-mono text-xs">
            <code>{tunnel}</code>
          </pre>
          <CopyButton text={tunnel} />
        </div>
        <p className="text-xs text-muted-foreground">
          Keep the tunnel open while you use this server: when it closes, the server shows Offline, and the agent
          reconnects when you open it again. If port {port} or {GATEWAY_PORT} is already in use on the server, ssh
          exits with "remote port forwarding failed". To skip the tunnel, set <code>UNIFIED_PUBLIC_URL</code> and{" "}
          <code>UNIFIED_AGENT_GATEWAY_URL</code> in <code>.env</code> to an address the server can reach, for example
          a Tailscale IP.
        </p>
      </div>
    </div>
  );
}
