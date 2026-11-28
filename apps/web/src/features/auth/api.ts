import { api } from "@/lib/api";

/** Response of /auth/me, /auth/login, and /setup. */
export type Me = {
  user: {
    id: string;
    email: string;
    display_name: string | null;
    last_login_at: string | null;
  };
  organization: { id: string; name: string; slug: string };
  role: string;
};

export type SetupStatus = { required: boolean };

export type LoginInput = { email: string; password: string };

export type SetupInput = {
  email: string;
  password: string;
  display_name: string;
  organization_name: string;
};

export const getMe = () => api<Me>("GET", "/auth/me");
export const getSetupStatus = () => api<SetupStatus>("GET", "/setup");
export const login = (input: LoginInput) => api<Me>("POST", "/auth/login", input);
export const logout = () => api<void>("POST", "/auth/logout");
export const setup = (input: SetupInput) => api<Me>("POST", "/setup", input);
