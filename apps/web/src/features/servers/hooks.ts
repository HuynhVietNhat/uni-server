import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { serversApi, type ServerInput } from "./api";

export const SERVER_PAGE_SIZE = 20;

// Server status changes with Agent heartbeats, so server data is polled.
const REFRESH_MS = 15_000;
const PENDING_REFRESH_MS = 3_000;

export const serverKeys = {
  lists: ["servers", "list"] as const,
  list: (offset: number) => ["servers", "list", offset] as const,
  detail: (id: string) => ["servers", "detail", id] as const,
};

export function useServers(offset: number) {
  return useQuery({
    queryKey: serverKeys.list(offset),
    queryFn: () => serversApi.listServers(SERVER_PAGE_SIZE, offset),
    placeholderData: keepPreviousData,
    refetchInterval: REFRESH_MS,
  });
}

export function useServer(id: string) {
  return useQuery({
    queryKey: serverKeys.detail(id),
    queryFn: () => serversApi.getServer(id),
    // Poll faster while waiting for a newly installed Agent to connect.
    refetchInterval: (query) => (query.state.data?.status === "PENDING" ? PENDING_REFRESH_MS : REFRESH_MS),
  });
}

export function useCreateServer() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (input: ServerInput) => serversApi.createServer(input),
    onSuccess: (server) => {
      queryClient.setQueryData(serverKeys.detail(server.id), server);
      void queryClient.invalidateQueries({ queryKey: serverKeys.lists });
    },
  });
}

export function useUpdateServer(id: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (input: Partial<ServerInput>) => serversApi.updateServer(id, input),
    onSuccess: (server) => {
      queryClient.setQueryData(serverKeys.detail(id), server);
      void queryClient.invalidateQueries({ queryKey: serverKeys.lists });
    },
  });
}

export function useDeleteServer(id: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: () => serversApi.deleteServer(id),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: serverKeys.lists });
    },
  });
}

export function useCreateInstallCommand(serverId: string) {
  return useMutation({
    mutationFn: () => serversApi.createInstallCommand(serverId),
  });
}

export function useRevokeAgent(serverId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (agentId: string) => serversApi.revokeAgent(agentId),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: serverKeys.detail(serverId) });
      void queryClient.invalidateQueries({ queryKey: serverKeys.lists });
    },
  });
}
