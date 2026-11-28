import { zodResolver } from "@hookform/resolvers/zod";
import { useForm } from "react-hook-form";
import { Navigate, useSearchParams } from "react-router";
import { z } from "zod";

import { FormField } from "@/components/form-field";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { ApiError } from "@/lib/api";
import { AuthLayout } from "./AuthLayout";
import { useLogin, useMe, useSetupStatus } from "./hooks";

const loginSchema = z.object({
  email: z.string().trim().email("Enter a valid email address"),
  password: z.string().min(1, "Enter your password"),
});

type LoginValues = z.infer<typeof loginSchema>;

export function LoginPage() {
  const [searchParams] = useSearchParams();
  const next = safeRedirect(searchParams.get("next"));
  const setupStatus = useSetupStatus();
  const me = useMe();
  const login = useLogin();
  const {
    register,
    handleSubmit,
    formState: { errors },
  } = useForm<LoginValues>({
    resolver: zodResolver(loginSchema),
    defaultValues: { email: "", password: "" },
  });

  if (setupStatus.data?.required) {
    return <Navigate to="/setup" replace />;
  }
  // Also handles a successful login: useLogin stores the user in the cache.
  if (me.data) {
    return <Navigate to={next} replace />;
  }

  const onSubmit = handleSubmit((values) => login.mutate(values));

  return (
    <AuthLayout title="Sign in" description="Use your Unified Server account.">
      <form onSubmit={onSubmit} noValidate className="grid gap-4">
        {login.error && <Alert variant="destructive">{loginErrorMessage(login.error)}</Alert>}
        <FormField id="email" label="Email" error={errors.email?.message}>
          <Input
            id="email"
            type="email"
            autoComplete="username"
            autoFocus
            aria-invalid={!!errors.email}
            aria-describedby="email-message"
            {...register("email")}
          />
        </FormField>
        <FormField id="password" label="Password" error={errors.password?.message}>
          <Input
            id="password"
            type="password"
            autoComplete="current-password"
            aria-invalid={!!errors.password}
            aria-describedby="password-message"
            {...register("password")}
          />
        </FormField>
        <Button type="submit" className="w-full" disabled={login.isPending}>
          {login.isPending ? "Signing in…" : "Sign in"}
        </Button>
      </form>
    </AuthLayout>
  );
}

function loginErrorMessage(error: Error): string {
  if (!(error instanceof ApiError)) {
    return "Cannot reach the server. Check that the API is running and try again.";
  }
  switch (error.code) {
    case "INVALID_CREDENTIALS":
      return "Email or password is incorrect.";
    case "TOO_MANY_LOGIN_ATTEMPTS": {
      const minutes = Math.ceil((error.retryAfterSeconds ?? 60) / 60);
      return `Too many failed attempts. Try again in ${minutes} minute${minutes === 1 ? "" : "s"}.`;
    }
    case "ACCOUNT_DISABLED":
      return "This account is disabled. Contact an administrator.";
    default:
      return error.message;
  }
}

/** Only allow redirects to paths inside the dashboard, never to other sites. */
function safeRedirect(next: string | null): string {
  if (!next || !next.startsWith("/") || next.startsWith("//") || next.startsWith("/\\")) {
    return "/";
  }
  return next;
}
