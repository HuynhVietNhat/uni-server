const API_BASE = "/api/v1";
const CSRF_COOKIE = "unified_csrf";
const CSRF_HEADER = "X-CSRF-Token";

export type Method = "GET" | "POST" | "PUT" | "PATCH" | "DELETE";

/** Pagination metadata of collection endpoints (spec 6). */
export type PageMeta = { limit: number; offset: number; has_more: boolean };

type ErrorEnvelope = {
  error?: { code?: string; message?: string; details?: Record<string, unknown> };
};

/** An error response from the API, decoded from the error envelope (spec 6). */
export class ApiError extends Error {
  readonly status: number;
  readonly code: string;
  readonly details: Record<string, unknown> | undefined;
  readonly retryAfterSeconds: number | undefined;

  constructor(
    status: number,
    code: string,
    message: string,
    details?: Record<string, unknown>,
    retryAfterSeconds?: number,
  ) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
    this.details = details;
    this.retryAfterSeconds = retryAfterSeconds;
  }

  /** Per-field messages of a VALIDATION_FAILED response. */
  get fieldErrors(): Record<string, string> {
    const fields = this.details?.fields;
    return typeof fields === "object" && fields !== null ? (fields as Record<string, string>) : {};
  }
}

/**
 * Calls the Control Plane API and returns the `data` of the success envelope.
 * Requests that change state carry the CSRF token (double-submit cookie).
 */
export async function api<T>(method: Method, path: string, body?: unknown): Promise<T> {
  const envelope = await request<T, undefined>(method, path, body);
  return envelope.data;
}

/** Like api, but also returns the envelope's `meta`, for example pagination. */
export function apiWithMeta<T, M>(method: Method, path: string, body?: unknown): Promise<{ data: T; meta: M }> {
  return request<T, M>(method, path, body);
}

async function request<T, M>(method: Method, path: string, body?: unknown): Promise<{ data: T; meta: M }> {
  const needsCsrf = method !== "GET";
  let response = await send(method, path, body, needsCsrf ? await csrfToken() : undefined);

  // The CSRF cookie can be missing or expired: fetch a fresh token once and retry.
  if (needsCsrf && response.status === 403) {
    const error = await toApiError(response.clone());
    if (error.code === "CSRF_TOKEN_INVALID") {
      response = await send(method, path, body, await csrfToken({ refresh: true }));
    }
  }

  if (!response.ok) {
    throw await toApiError(response);
  }
  if (response.status === 204) {
    return { data: undefined as T, meta: undefined as M };
  }
  return (await response.json()) as { data: T; meta: M };
}

async function csrfToken({ refresh = false } = {}): Promise<string> {
  const fromCookie = refresh ? undefined : readCookie(CSRF_COOKIE);
  if (fromCookie) {
    return fromCookie;
  }
  const { csrf_token } = await api<{ csrf_token: string }>("GET", "/auth/csrf");
  return csrf_token;
}

function send(method: Method, path: string, body: unknown, csrf: string | undefined): Promise<Response> {
  const headers: Record<string, string> = { Accept: "application/json" };
  if (body !== undefined) {
    headers["Content-Type"] = "application/json";
  }
  if (csrf) {
    headers[CSRF_HEADER] = csrf;
  }
  return fetch(API_BASE + path, {
    method,
    headers,
    credentials: "same-origin",
    body: body === undefined ? undefined : JSON.stringify(body),
  });
}

async function toApiError(response: Response): Promise<ApiError> {
  let code = `HTTP_${response.status}`;
  let message = response.statusText || "Request failed";
  let details: Record<string, unknown> | undefined;
  try {
    const envelope = (await response.json()) as ErrorEnvelope;
    if (envelope.error) {
      code = envelope.error.code ?? code;
      message = envelope.error.message ?? message;
      details = envelope.error.details;
    }
  } catch {
    // Not a JSON error envelope, for example an error page from a proxy.
  }
  const retryAfter = Number(response.headers.get("Retry-After"));
  return new ApiError(response.status, code, message, details, retryAfter > 0 ? retryAfter : undefined);
}

function readCookie(name: string): string | undefined {
  const prefix = `${name}=`;
  const match = document.cookie.split("; ").find((part) => part.startsWith(prefix));
  return match ? decodeURIComponent(match.slice(prefix.length)) : undefined;
}
