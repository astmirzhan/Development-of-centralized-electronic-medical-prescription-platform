import "server-only";
import { redirect } from "next/navigation";
import { cache } from "react";
import { callBackend } from "./api/backend";
import type { Role, UserProfile } from "./api/types";
import { readSession } from "./session";

export const getUser = cache(async (): Promise<UserProfile | null> => {
  const { accessToken } = await readSession();
  if (!accessToken) return null;

  const response = await callBackend("/auth/me", { token: accessToken });
  if (response.status === 401) return null;
  if (!response.ok) throw new Error(`Could not load the profile (${response.status})`);

  const user: UserProfile = await response.json();
  return user.is_active ? user : null;
});

export async function requireUser(): Promise<UserProfile> {
  const user = await getUser();
  // Pages cannot set cookies, so the refresh happens in a route handler.
  if (!user) redirect("/session/refresh");
  return user;
}

/** Call it in every page: layouts are not rendered again on navigation. */
export async function requireRole(role: Role): Promise<UserProfile> {
  const user = await requireUser();
  if (!user.roles.includes(role)) redirect(`/403?area=${role}`);
  return user;
}
