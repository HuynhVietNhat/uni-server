import { useEffect, useMemo, useRef, useState } from "react";
import { Link, Navigate, useParams } from "react-router";

import { CopyButton } from "@/components/copy-button";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { useCan } from "@/features/auth/hooks";
import { cn } from "@/lib/utils";
import { useServer } from "./hooks";
import { RuntimeError } from "./RuntimeSection";
import { stripAnsi, useContainerLogs, type LogLine } from "./runtime";

const tailOptions = [100, 200, 500, 1000, 2000];
type StreamFilter = "all" | "stdout" | "stderr";

/** The most recent output of one container, optionally refreshed every few seconds. */
export function ContainerLogsPage() {
  const { id = "", container = "" } = useParams();
  const canView = useCan("container.logs.view");
  const server = useServer(id);
  const [tail, setTail] = useState(200);
  const [follow, setFollow] = useState(true);
  const [stream, setStream] = useState<StreamFilter>("all");
  const [query, setQuery] = useState("");
  const [showTime, setShowTime] = useState(true);
  const [wrap, setWrap] = useState(true);
  const logs = useContainerLogs(id, container, tail, follow && canView);

  const lines = useMemo(() => {
    const q = query.trim().toLowerCase();
    return (logs.data?.lines ?? [])
      .map((l) => ({ ...l, text: stripAnsi(l.text) }))
      .filter((l) => (stream === "all" || l.stream === stream) && (q === "" || l.text.toLowerCase().includes(q)));
  }, [logs.data, stream, query]);

  // Keep the view pinned to the newest line while following, unless the
  // user scrolled up to read.
  const scroller = useRef<HTMLDivElement>(null);
  const pinned = useRef(true);
  useEffect(() => {
    const el = scroller.current;
    if (el && pinned.current) {
      el.scrollTop = el.scrollHeight;
    }
  }, [lines]);

  if (!canView) {
    return <Navigate to={`/servers/${id}`} replace />;
  }

  const plainText = lines.map((l) => (showTime ? `${l.time} ${l.text}` : l.text)).join("\n");

  return (
    <div className="grid max-w-6xl gap-4">
      <div>
        <Link to={`/servers/${id}`} className="text-sm text-muted-foreground hover:underline">
          ← {server.data?.name ?? "Server"}
        </Link>
        <h1 className="mt-2 text-xl font-semibold">
          Logs · <span className="font-mono">{container}</span>
        </h1>
        <p className="text-sm text-muted-foreground">
          The last {tail} lines of the container&apos;s output
          {follow ? ", refreshed every 3 seconds" : ""}.
        </p>
      </div>

      <div className="flex flex-wrap items-center gap-3 text-sm">
        <label className="flex items-center gap-2">
          Lines
          <select
            value={tail}
            onChange={(e) => setTail(Number(e.target.value))}
            className="h-8 rounded-md border bg-background px-2"
          >
            {tailOptions.map((n) => (
              <option key={n} value={n}>
                {n}
              </option>
            ))}
          </select>
        </label>
        <label className="flex items-center gap-2">
          Stream
          <select
            value={stream}
            onChange={(e) => setStream(e.target.value as StreamFilter)}
            className="h-8 rounded-md border bg-background px-2"
          >
            <option value="all">stdout + stderr</option>
            <option value="stdout">stdout</option>
            <option value="stderr">stderr</option>
          </select>
        </label>
        <Input
          aria-label="Search logs"
          placeholder="Search"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          className="h-8 w-48"
        />
        <label className="flex items-center gap-2">
          <input type="checkbox" checked={follow} onChange={(e) => setFollow(e.target.checked)} />
          Follow
        </label>
        <label className="flex items-center gap-2">
          <input type="checkbox" checked={showTime} onChange={(e) => setShowTime(e.target.checked)} />
          Timestamps
        </label>
        <label className="flex items-center gap-2">
          <input type="checkbox" checked={wrap} onChange={(e) => setWrap(e.target.checked)} />
          Wrap
        </label>
        <div className="ml-auto flex gap-2">
          <Button variant="outline" size="sm" onClick={() => void logs.refetch()} disabled={logs.isFetching}>
            {logs.isFetching ? "Refreshing…" : "Refresh"}
          </Button>
          <CopyButton text={plainText} />
        </div>
      </div>

      {logs.isError && <RuntimeError error={logs.error} onRetry={() => void logs.refetch()} />}
      {logs.data?.truncated && (
        <Alert variant="warning">
          Older lines were left out to keep the response under 512 KB. Lower the number of lines to see complete
          output.
        </Alert>
      )}

      <div
        ref={scroller}
        onScroll={(e) => {
          const el = e.currentTarget;
          pinned.current = el.scrollHeight - el.scrollTop - el.clientHeight < 40;
        }}
        className="h-[65vh] overflow-auto rounded-lg border bg-zinc-950 p-3 font-mono text-xs leading-5 text-zinc-100"
      >
        {logs.isPending ? (
          <p className="text-zinc-400">Loading logs…</p>
        ) : lines.length === 0 ? (
          <p className="text-zinc-400">{query || stream !== "all" ? "No lines match." : "No output."}</p>
        ) : (
          lines.map((l, i) => <LogRow key={i} line={l} showTime={showTime} wrap={wrap} />)
        )}
      </div>
    </div>
  );
}

function LogRow({ line, showTime, wrap }: { line: LogLine; showTime: boolean; wrap: boolean }) {
  return (
    <div className={cn("flex gap-3", wrap ? "whitespace-pre-wrap break-all" : "whitespace-pre")}>
      {showTime && (
        <span className="shrink-0 select-none text-zinc-500" title={line.time}>
          {formatLogTime(line.time)}
        </span>
      )}
      <span className={line.stream === "stderr" ? "text-red-300" : undefined}>{line.text}</span>
    </div>
  );
}

function formatLogTime(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime()) || d.getFullYear() < 2000) {
    return "";
  }
  return d.toLocaleString(undefined, {
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
    hour12: false,
  });
}
