import type { ApiError } from "./types";

export class ApiRequestError extends Error {
  constructor(
    readonly status: number,
    readonly body: ApiError | null,
  ) {
    super(body?.detail ?? body?.title ?? `Request failed (${status})`);
  }
}

/** The server runs the safety check itself when a prescription is created and signed. */
export function isBlockedBySafety(cause: unknown) {
  return cause instanceof ApiRequestError && cause.body?.code === "CDS_BLOCKED";
}

// For client components. Requests go to our own server, which adds the token.
async function request<T>(
  method: string,
  path: string,
  data?: unknown,
  signal?: AbortSignal,
): Promise<T> {
  const response = await fetch(`/api${path}`, {
    method,
    headers: data === undefined ? undefined : { "Content-Type": "application/json" },
    body: data === undefined ? undefined : JSON.stringify(data),
    signal,
  });

  if (response.status === 401) {
    window.location.assign("/login?reason=expired");
  }
  if (!response.ok) {
    const body: ApiError | null = await response.json().catch(() => null);
    throw new ApiRequestError(response.status, body);
  }
  return response.json();
}

export const api = {
  get: <T>(path: string, signal?: AbortSignal) => request<T>("GET", path, undefined, signal),
  post: <T>(path: string, data?: unknown, signal?: AbortSignal) =>
    request<T>("POST", path, data, signal),
  patch: <T>(path: string, data?: unknown) => request<T>("PATCH", path, data),
};
