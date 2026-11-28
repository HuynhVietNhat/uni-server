import type { ComponentProps } from "react";

import { cn } from "@/lib/utils";

const variants = {
  default: "bg-muted",
  warning: "border-amber-500/50 bg-amber-500/10 text-amber-900 dark:text-amber-200",
  destructive: "border-destructive/50 text-destructive",
};

type AlertProps = ComponentProps<"div"> & { variant?: keyof typeof variants };

export function Alert({ className, variant = "default", ...props }: AlertProps) {
  return (
    <div role="alert" className={cn("rounded-md border px-4 py-3 text-sm", variants[variant], className)} {...props} />
  );
}
