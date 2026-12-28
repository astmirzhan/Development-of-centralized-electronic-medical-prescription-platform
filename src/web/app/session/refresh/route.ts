import { redirect } from "next/navigation";
import type { NextRequest } from "next/server";
import type { TokenPair } from "@/lib/api/types";
import { clearSession, readSession, refreshSession, saveSession } from "@/lib/session";

// Only our own pages, otherwise a link could send the user to another site.
const PORTAL_PATH = /^\/(doctor|pharmacist|patient|admin)\//;

export async function GET(request: NextRequest) {
  const next = request.nextUrl.searchParams.get("next") ?? "/";
  const { refreshToken } = await readSession();
  if (!refreshToken) redirect("/login");

  let tokens: TokenPair | null;
  try {
    tokens = await refreshSession(refreshToken);
  } catch {
    redirect("/login?reason=unavailable");
  }

  if (!tokens) {
    await clearSession();
    redirect("/login?reason=expired");
  }

  await saveSession(tokens);
  redirect(PORTAL_PATH.test(next) ? next : "/");
}
