import { NavLink, Outlet, useNavigate } from "react-router";

import { navigation } from "@/app/navigation";
import { Button } from "@/components/ui/button";
import { useLogout, useMe } from "@/features/auth/hooks";
import { cn } from "@/lib/utils";

/** Layout for signed-in pages: sidebar navigation, user header, page content. */
export function AppShell() {
  const { data: me } = useMe();
  const logout = useLogout();
  const navigate = useNavigate();

  const signOut = () => {
    logout.mutate(undefined, {
      onSettled: () => navigate("/login", { replace: true }),
    });
  };

  return (
    <div className="flex min-h-svh">
      <aside className="flex w-56 shrink-0 flex-col gap-1 border-r p-4">
        <div className="mb-4 px-2">
          <div className="text-sm font-semibold">Unified Server</div>
          <div className="truncate text-xs text-muted-foreground">{me?.organization.name}</div>
        </div>
        {navigation.map((item) => (
          <NavLink
            key={item.path}
            to={item.path}
            end={item.path === "/"}
            className={({ isActive }) =>
              cn("rounded-md px-2 py-1.5 text-sm hover:bg-accent", isActive && "bg-accent font-medium")
            }
          >
            {item.label}
          </NavLink>
        ))}
      </aside>

      <div className="flex min-w-0 flex-1 flex-col">
        <header className="flex h-14 items-center justify-end gap-3 border-b px-6">
          {me && (
            <div className="text-right text-sm leading-tight">
              <div className="font-medium">{me.user.display_name ?? me.user.email}</div>
              <div className="text-xs text-muted-foreground">{formatRole(me.role)}</div>
            </div>
          )}
          <Button variant="outline" size="sm" onClick={signOut} disabled={logout.isPending}>
            Sign out
          </Button>
        </header>
        <main className="flex-1 p-6">
          <Outlet />
        </main>
      </div>
    </div>
  );
}

/** "OWNER" -> "Owner". */
function formatRole(role: string): string {
  return role.charAt(0) + role.slice(1).toLowerCase();
}
