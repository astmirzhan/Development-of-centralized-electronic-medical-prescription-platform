import "server-only";
import { cookies } from "next/headers";
import { callBackend } from "./api/backend";
import type { TokenPair } from "./api/types";
import { ACCESS_COOKIE, REFRESH_COOKIE } from "./session-cookies";

const COOKIE_OPTIONS = {
  httpOnly: true,
  secure: process.env.NODE_ENV === "production",
  sameSite: "lax",
  path: "/",
} as const;

export async function readSession() {
  const store = await cookies();
  return {
    accessToken: store.get(ACCESS_COOKIE)?.value,
    refreshToken: store.get(REFRESH_COOKIE)?.value,
  };
}

export async function saveSession(tokens: TokenPair) {
  const store = await cookies();
  store.set(ACCESS_COOKIE, tokens.access_token, {
    ...COOKIE_OPTIONS,
    maxAge: tokens.expires_in,
  });
  // No maxAge: clinic computers are shared, so closing the browser ends the session.
  store.set(REFRESH_COOKIE, tokens.refresh_token, COOKIE_OPTIONS);
}

export async function clearSession() {
  const store = await cookies();
  store.delete(ACCESS_COOKIE);
  store.delete(REFRESH_COOKIE);
}

// Next.js bundles pages and route handlers separately, so a plain module
// variable would exist in several copies.
const shared = globalThis as typeof globalThis & {
  erxRefreshes?: Map<string, Promise<TokenPair | null>>;
};
const refreshes = (shared.erxRefreshes ??= new Map());

/**
 * Returns null when the backend rejects the token, throws when it is unavailable.
 *
 * A refresh token works only once, so parallel requests must share one call.
 * The result is kept a little longer for requests that left the browser
 * before it received the new cookies.
 */
export function refreshSession(refreshToken: string): Promise<TokenPair | null> {
  const known = refreshes.get(refreshToken);
  if (known) return known;

  const refresh = requestNewTokens(refreshToken);
  refreshes.set(refreshToken, refresh);

  const forget = () => refreshes.delete(refreshToken);
  refresh.then(() => setTimeout(forget, 30_000), forget);
  return refresh;
}

async function requestNewTokens(refreshToken: string): Promise<TokenPair | null> {
  const response = await callBackend("/auth/refresh", {
    method: "POST",
    body: JSON.stringify({ refresh_token: refreshToken }),
  });
  if (response.status === 401 || response.status === 403) return null;
  if (!response.ok) throw new Error(`Token refresh failed (${response.status})`);
  return response.json();
}
