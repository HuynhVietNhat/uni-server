import { api, apiWithMeta, type PageMeta } from "@/lib/api";

export type Project = {
  id: string;
  name: string;
  slug: string;
  description: string | null;
  created_at: string;
};

export type ProjectInput = { name: string; description: string };

const projectPath = (id: string) => `/projects/${encodeURIComponent(id)}`;

export const listProjects = (limit: number, offset: number) =>
  apiWithMeta<Project[], PageMeta>("GET", `/projects?limit=${limit}&offset=${offset}`);
export const getProject = (id: string) => api<Project>("GET", projectPath(id));
export const createProject = (input: ProjectInput) => api<Project>("POST", "/projects", input);
export const updateProject = (id: string, input: Partial<ProjectInput>) =>
  api<Project>("PATCH", projectPath(id), input);
export const deleteProject = (id: string) => api<void>("DELETE", projectPath(id));
