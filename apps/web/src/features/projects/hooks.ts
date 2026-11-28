import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { createProject, deleteProject, getProject, listProjects, updateProject, type ProjectInput } from "./api";

export const PAGE_SIZE = 20;

export const projectKeys = {
  lists: ["projects", "list"] as const,
  list: (offset: number) => ["projects", "list", offset] as const,
  detail: (id: string) => ["projects", "detail", id] as const,
};

export function useProjects(offset: number) {
  return useQuery({
    queryKey: projectKeys.list(offset),
    queryFn: () => listProjects(PAGE_SIZE, offset),
    // Keep showing the current page while the next one loads.
    placeholderData: keepPreviousData,
  });
}

export function useProject(id: string) {
  return useQuery({
    queryKey: projectKeys.detail(id),
    queryFn: () => getProject(id),
  });
}

export function useCreateProject() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: createProject,
    onSuccess: (project) => {
      queryClient.setQueryData(projectKeys.detail(project.id), project);
      void queryClient.invalidateQueries({ queryKey: projectKeys.lists });
    },
  });
}

export function useUpdateProject(id: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (input: Partial<ProjectInput>) => updateProject(id, input),
    onSuccess: (project) => {
      queryClient.setQueryData(projectKeys.detail(id), project);
      void queryClient.invalidateQueries({ queryKey: projectKeys.lists });
    },
  });
}

export function useDeleteProject(id: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: () => deleteProject(id),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: projectKeys.lists });
    },
  });
}
