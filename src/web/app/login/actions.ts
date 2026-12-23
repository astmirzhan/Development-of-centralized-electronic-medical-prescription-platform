"use server";

import { redirect } from "next/navigation";
import { callBackend } from "@/lib/api/backend";
import type { TokenPair } from "@/lib/api/types";
import { dashboardPath } from "@/lib/roles";
import { clearSession, readSession, refreshSession, saveSession } from "@/lib/session";

export type LoginState = {
  iinError?: string;
  passwordError?: string;
  formError?: string;
};

const UNAVAILABLE = "The service is not responding. Try again in a minute.";

export async function login(_previous: LoginState, form: FormData): Promise<LoginState> {
  const iin = String(form.get("iin") ?? "").replace(/\D/g, "");
  const password = String(form.get("password") ?? "");

  const iinError = iin.length === 12 ? undefined : "Enter all 12 digits of the IIN.";
  const passwordError = password ? undefined : "Enter your password.";
  if (iinError || passwordError) return { iinError, passwordError };

  let tokens: TokenPair;
  try {
    const response = await callBackend("/auth/login", {
      method: "POST",
      body: JSON.stringify({ iin, password }),
    });
    if (response.status === 401) {
      return { formError: "The IIN or password is incorrect. Check both and try again." };
    }
    if (response.status === 403) {
      return { formError: "This account is blocked or not verified. Contact your administrator." };
    }
    if (!response.ok) return { formError: UNAVAILABLE };
    tokens = await response.json();
  } catch {
    return { formError: UNAVAILABLE };
  }

  await saveSession(tokens);
  redirect(dashboardPath(tokens.user.roles[0]));
}

export async function logout() {
  try {
    await revokeSession();
  } catch (error) {
    // The user still has to be signed out on this computer.
    console.error("Could not revoke the refresh token", error);
  }
  await clearSession();
  redirect("/login");
}

async function revokeSession() {
  let { accessToken, refreshToken } = await readSession();
  if (!refreshToken) return;

  const revoke = () =>
    callBackend("/auth/logout", {
      method: "POST",
      token: accessToken,
      body: JSON.stringify({ refresh_token: refreshToken }),
    });

  let response = await revoke();
  if (response.status === 401) {
    // Logout needs a valid access token, so an expired one is renewed first.
    const tokens = await refreshSession(refreshToken);
    if (!tokens) return;
    accessToken = tokens.access_token;
    refreshToken = tokens.refresh_token;
    response = await revoke();
  }
  if (!response.ok) throw new Error(`Logout failed (${response.status})`);
}
