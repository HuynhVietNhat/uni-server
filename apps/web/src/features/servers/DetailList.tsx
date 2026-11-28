import type { ReactNode } from "react";

/** A two-column list of labels and values; missing values show a dash. */
export function DetailList({ children }: { children: ReactNode }) {
  return <dl className="grid grid-cols-[10rem_1fr] gap-y-2 text-sm">{children}</dl>;
}

export function Detail({ label, value }: { label: string; value: string | null }) {
  return (
    <>
      <dt className="text-muted-foreground">{label}</dt>
      <dd className={value ? "min-w-0 break-words" : "text-muted-foreground"}>{value ?? "—"}</dd>
    </>
  );
}
