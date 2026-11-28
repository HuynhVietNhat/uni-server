import { Navigate, Outlet, useLocation } from "react-router";

import { FullPageMessage } from "@/components/full-page-message";
import { Button } from "@/components/ui/button";
import { useMe, useSetupStatus } from "./hooks";

/** Route guard: sends visitors to /setup or /login until they are signed in. */
export function RequireAuth() {
  const location = useLocation();
  const setupStatus = useSetupStatus();
  const me = useMe();

  if (setupStatus.isError || me.isError) {
    const retry = () => {
      void setupStatus.refetch();
      void me.refetch();
    };
    return (
      <FullPageMessage>
        <div className="grid justify-items-center gap-3 text-center">
          <p>Cannot reach the Unified Server API. Check that it is running.</p>
          <Button variant="outline" size="sm" onClick={retry}>
            Try again
          </Button>
        </div>
      </FullPageMessage>
    );
  }
  if (!setupStatus.isSuccess || !me.isSuccess) {
    return <FullPageMessage>Loading…</FullPageMessage>;
  }
  if (setupStatus.data.required) {
    return <Navigate to="/setup" replace />;
  }
  if (!me.data) {
    const next = encodeURIComponent(location.pathname + location.search);
    return <Navigate to={`/login?next=${next}`} replace />;
  }
  return <Outlet />;
}
