import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { ApiError } from "@/lib/api";
import { can, type Action } from "@/lib/permissions";
import { getMe, getSetupStatus, login, logout, setup, type Me } from "./api";

export const authKeys = {
  me: ["auth", "me"] as const,
  setupStatus: ["auth", "setup-status"] as const,
};

/** The signed-in user, or null when there is no valid session. */
export function useMe() {
  return useQuery({
    queryKey: authKeys.me,
    queryFn: async (): Promise<Me | null> => {
      try {
        return await getMe();
      } catch (error) {
        if (error instanceof ApiError && error.status === 401) {
          return null;
        }
        throw error;
      }
    },
    staleTime: 60_000,
  });
}

/** Whether the signed-in user's role allows action (for showing or hiding UI). */
export function useCan(action: Action): boolean {
  const { data: me } = useMe();
  return can(me?.role, action);
}

/** Whether the first administrator still has to be created. */
export function useSetupStatus() {
  return useQuery({
    queryKey: authKeys.setupStatus,
    queryFn: getSetupStatus,
    staleTime: Infinity,
  });
}

export function useLogin() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: login,
    onSuccess: (me) => {
      queryClient.setQueryData(authKeys.me, me);
    },
  });
}

export function useSetup() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: setup,
    onSuccess: (me) => {
      queryClient.setQueryData(authKeys.setupStatus, { required: false });
      queryClient.setQueryData(authKeys.me, me);
    },
  });
}

export function useLogout() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: logout,
    onSettled: () => {
      // Drop cached data of the previous user, then mark the session as gone.
      queryClient.removeQueries({ predicate: (query) => query.queryKey[0] !== "auth" });
      queryClient.setQueryData(authKeys.me, null);
    },
  });
}
