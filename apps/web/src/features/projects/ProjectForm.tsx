import { zodResolver } from "@hookform/resolvers/zod";
import { useState } from "react";
import { useForm } from "react-hook-form";
import { z } from "zod";

import { FormField } from "@/components/form-field";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { ApiError } from "@/lib/api";
import type { ProjectInput } from "./api";

// Mirrors apps/api/internal/project/validate.go.
const projectSchema = z.object({
  name: z
    .string()
    .trim()
    .min(1, "Enter a name")
    .max(150, "Use at most 150 characters")
    .regex(/[a-z0-9]/i, "Include at least one letter or digit (a-z, 0-9)"),
  description: z.string().trim().max(1000, "Use at most 1000 characters"),
});

type ProjectFormProps = {
  defaultValues?: ProjectInput;
  submitLabel: string;
  /** Sends the values to the API. A rejected promise is shown on the form. */
  onSubmit: (values: ProjectInput) => Promise<unknown>;
  onCancel?: () => void;
};

/** Name and description form, used to create and to edit a project. */
export function ProjectForm({ defaultValues, submitLabel, onSubmit, onCancel }: ProjectFormProps) {
  const [formError, setFormError] = useState<string | null>(null);
  const {
    register,
    handleSubmit,
    setError,
    formState: { errors, isSubmitting },
  } = useForm<ProjectInput>({
    resolver: zodResolver(projectSchema),
    defaultValues: defaultValues ?? { name: "", description: "" },
  });

  const submit = handleSubmit(async (values) => {
    setFormError(null);
    try {
      await onSubmit(values);
    } catch (error) {
      if (error instanceof ApiError && error.code === "VALIDATION_FAILED") {
        for (const field of ["name", "description"] as const) {
          const message = error.fieldErrors[field];
          if (message) {
            setError(field, { message: message.charAt(0).toUpperCase() + message.slice(1) });
          }
        }
      } else if (error instanceof ApiError && error.code === "PROJECT_SLUG_TAKEN") {
        setError("name", { message: "A project with a similar name already exists. Choose a different name." });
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
      <FormField id="name" label="Name" error={errors.name?.message}>
        <Input
          id="name"
          autoFocus
          aria-invalid={!!errors.name}
          aria-describedby="name-message"
          {...register("name")}
        />
      </FormField>
      <FormField id="description" label="Description" hint="Optional." error={errors.description?.message}>
        <Textarea
          id="description"
          rows={3}
          aria-invalid={!!errors.description}
          aria-describedby="description-message"
          {...register("description")}
        />
      </FormField>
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
