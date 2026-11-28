import { zodResolver } from "@hookform/resolvers/zod";
import { useState } from "react";
import { useForm } from "react-hook-form";
import { z } from "zod";

import { FormField } from "@/components/form-field";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { ApiError } from "@/lib/api";
import type { ServerInput } from "./api";

const serverSchema = z.object({
  name: z.string().trim().min(1, "Enter a name").max(150, "Use at most 150 characters"),
  can_build: z.boolean(),
});

type ServerFormProps = {
  defaultValues?: ServerInput;
  submitLabel: string;
  /** Sends the values to the API. A rejected promise is shown on the form. */
  onSubmit: (values: ServerInput) => Promise<unknown>;
  onCancel?: () => void;
};

/** Name and builder flag, used to add and to edit a server. */
export function ServerForm({ defaultValues, submitLabel, onSubmit, onCancel }: ServerFormProps) {
  const [formError, setFormError] = useState<string | null>(null);
  const {
    register,
    handleSubmit,
    setError,
    formState: { errors, isSubmitting },
  } = useForm<ServerInput>({
    resolver: zodResolver(serverSchema),
    defaultValues: defaultValues ?? { name: "", can_build: false },
  });

  const submit = handleSubmit(async (values) => {
    setFormError(null);
    try {
      await onSubmit(values);
    } catch (error) {
      const nameError = error instanceof ApiError ? error.fieldErrors.name : undefined;
      if (nameError) {
        setError("name", { message: nameError.charAt(0).toUpperCase() + nameError.slice(1) });
      } else if (error instanceof ApiError) {
        setFormError(error.message);
      } else {
        setFormError("Cannot reach the server. Check that the API is running and try again.");
      }
    }
  });

  return (
    <form onSubmit={submit} noValidate className="grid gap-4">
      {formError && <Alert variant="destructive">{formError}</Alert>}
      <FormField id="name" label="Name" hint="For example vps-hanoi-1." error={errors.name?.message}>
        <Input id="name" autoFocus aria-invalid={!!errors.name} aria-describedby="name-message" {...register("name")} />
      </FormField>
      <label htmlFor="can_build" className="flex items-start gap-3">
        <Checkbox id="can_build" className="mt-0.5" {...register("can_build")} />
        <span className="grid gap-1">
          <span className="text-sm font-medium leading-none">Use this server to build images</span>
          <span className="text-sm text-muted-foreground">
            Builds run code from your repositories on this server. Prefer a dedicated builder, and avoid servers
            that run Production workloads.
          </span>
        </span>
      </label>
      <div className="flex gap-2">
        <Button type="submit" disabled={isSubmitting}>
          {isSubmitting ? "Saving…" : submitLabel}
        </Button>
        {onCancel && (
          <Button variant="outline" onClick={onCancel} disabled={isSubmitting}>
            Cancel
          </Button>
        )}
      </div>
    </form>
  );
}
