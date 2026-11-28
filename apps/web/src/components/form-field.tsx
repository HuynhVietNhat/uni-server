import type { ReactNode } from "react";

import { Label } from "@/components/ui/label";

type FormFieldProps = {
  id: string;
  label: string;
  error?: string;
  hint?: string;
  children: ReactNode;
};

/**
 * A label, its input (children), and the error or hint below it. Give the
 * input `aria-describedby={`${id}-message`}` so screen readers announce it.
 */
export function FormField({ id, label, error, hint, children }: FormFieldProps) {
  const message = error ?? hint;
  return (
    <div className="grid gap-2">
      <Label htmlFor={id}>{label}</Label>
      {children}
      {message && (
        <p id={`${id}-message`} className={error ? "text-sm text-destructive" : "text-sm text-muted-foreground"}>
          {message}
        </p>
      )}
    </div>
  );
}
