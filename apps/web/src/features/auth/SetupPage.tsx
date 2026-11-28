import { zodResolver } from "@hookform/resolvers/zod";
import type { ReactNode } from "react";
import { useForm } from "react-hook-form";
import { Link, Navigate } from "react-router";
import { z } from "zod";

import { FormField } from "@/components/form-field";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { ApiError } from "@/lib/api";
import { AuthLayout } from "./AuthLayout";
import { useMe, useSetup, useSetupStatus } from "./hooks";

// Mirrors the API's validation (apps/api/internal/auth/validate.go) so most
// mistakes are caught before the request is sent.
const setupSchema = z
  .object({
    organization_name: z.string().trim().max(150, "Use at most 150 characters"),
    display_name: z.string().trim().max(150, "Use at most 150 characters"),
    email: z.string().trim().email("Enter a valid email address"),
    password: z.string().min(12, "Use at least 12 characters").max(256, "Use at most 256 characters"),
    confirm_password: z.string(),
  })
  .refine((values) => values.password === values.confirm_password, {
    message: "Passwords do not match",
    path: ["confirm_password"],
  });

type SetupValues = z.infer<typeof setupSchema>;

// Fields the API validates; its messages are shown next to the field.
const serverValidatedFields = ["organization_name", "display_name", "email", "password"] as const;

export function SetupPage() {
  const setupStatus = useSetupStatus();
  const me = useMe();
  const setup = useSetup();
  const {
    register,
    handleSubmit,
    setError,
    formState: { errors },
  } = useForm<SetupValues>({
    resolver: zodResolver(setupSchema),
    defaultValues: { organization_name: "", display_name: "", email: "", password: "", confirm_password: "" },
  });

  // Also handles a successful setup: useSetup stores the new user in the cache.
  if (me.data) {
    return <Navigate to="/" replace />;
  }
  if (setupStatus.data && !setupStatus.data.required) {
    return <Navigate to="/login" replace />;
  }

  const onSubmit = handleSubmit((values) => {
    // confirm_password stays in the browser: the API rejects unknown fields.
    const input = {
      email: values.email,
      password: values.password,
      display_name: values.display_name,
      organization_name: values.organization_name,
    };
    setup.mutate(input, {
      onError: (error) => {
        if (error instanceof ApiError && error.code === "VALIDATION_FAILED") {
          for (const field of serverValidatedFields) {
            const message = error.fieldErrors[field];
            if (message) {
              setError(field, { message: message.charAt(0).toUpperCase() + message.slice(1) });
            }
          }
        }
      },
    });
  });

  const isValidationError = setup.error instanceof ApiError && setup.error.code === "VALIDATION_FAILED";

  return (
    <AuthLayout
      title="Set up Unified Server"
      description="Create the first administrator. This account owns your organization."
    >
      <form onSubmit={onSubmit} noValidate className="grid gap-4">
        {setup.error && !isValidationError && <Alert variant="destructive">{setupErrorMessage(setup.error)}</Alert>}
        <FormField
          id="organization_name"
          label="Organization name"
          hint='Leave empty to use "Default".'
          error={errors.organization_name?.message}
        >
          <Input
            id="organization_name"
            placeholder="Acme"
            aria-invalid={!!errors.organization_name}
            aria-describedby="organization_name-message"
            {...register("organization_name")}
          />
        </FormField>
        <FormField id="display_name" label="Your name" hint="Optional." error={errors.display_name?.message}>
          <Input
            id="display_name"
            autoComplete="name"
            aria-invalid={!!errors.display_name}
            aria-describedby="display_name-message"
            {...register("display_name")}
          />
        </FormField>
        <FormField id="email" label="Email" error={errors.email?.message}>
          <Input
            id="email"
            type="email"
            autoComplete="username"
            aria-invalid={!!errors.email}
            aria-describedby="email-message"
            {...register("email")}
          />
        </FormField>
        <FormField id="password" label="Password" hint="At least 12 characters." error={errors.password?.message}>
          <Input
            id="password"
            type="password"
            autoComplete="new-password"
            aria-invalid={!!errors.password}
            aria-describedby="password-message"
            {...register("password")}
          />
        </FormField>
        <FormField id="confirm_password" label="Confirm password" error={errors.confirm_password?.message}>
          <Input
            id="confirm_password"
            type="password"
            autoComplete="new-password"
            aria-invalid={!!errors.confirm_password}
            aria-describedby="confirm_password-message"
            {...register("confirm_password")}
          />
        </FormField>
        <Button type="submit" className="w-full" disabled={setup.isPending}>
          {setup.isPending ? "Creating account…" : "Create administrator"}
        </Button>
      </form>
    </AuthLayout>
  );
}

function setupErrorMessage(error: Error): ReactNode {
  if (error instanceof ApiError && error.code === "SETUP_COMPLETED") {
    return (
      <>
        Setup has already been completed.{" "}
        <Link to="/login" className="underline underline-offset-4">
          Sign in
        </Link>{" "}
        instead.
      </>
    );
  }
  if (error instanceof ApiError) {
    return error.message;
  }
  return "Cannot reach the server. Check that the API is running and try again.";
}
