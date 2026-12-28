import "server-only";
import { notFound, redirect } from "next/navigation";
import { readSession } from "@/lib/session";
import { callBackend } from "./backend";

/** For server components, after requireRole(). */
export async function fetchFromApi<T>(path: string): Promise<T> {
  const { accessToken } = await readSession();
  const response = await callBackend(path, { token: accessToken });
  if (response.status === 401) redirect("/session/refresh");
  // Somebody else's record looks the same as a missing one.
  if (response.status === 403 || response.status === 404) notFound();
  if (!response.ok) throw new Error(`GET ${path} failed (${response.status})`);
  return response.json();
}
