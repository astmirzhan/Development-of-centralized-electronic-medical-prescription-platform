import "server-only";
import { cache } from "react";
import { callBackend } from "./api/backend";
import type { UserProfile } from "./api/types";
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
