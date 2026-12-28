import "server-only";
import { headers } from "next/headers";

const API_URL = process.env.API_BASE_URL ?? "http://localhost:8080";

type BackendRequest = {
  method?: string;
  token?: string;
  body?: string;
};

export async function callBackend(
  path: string,
  { method = "GET", token, body }: BackendRequest = {},
): Promise<Response> {
  const requestHeaders = new Headers();
  if (token) requestHeaders.set("Authorization", `Bearer ${token}`);
  if (body) requestHeaders.set("Content-Type", "application/json");

  // Without these the audit log would show this server instead of the user.
  const incoming = await headers();
  for (const name of ["user-agent", "x-forwarded-for"]) {
    const value = incoming.get(name);
    if (value) requestHeaders.set(name, value);
  }

  return fetch(`${API_URL}/api/v1${path}`, {
    method,
    headers: requestHeaders,
    body,
    cache: "no-store",
    signal: AbortSignal.timeout(10_000),
  });
}
