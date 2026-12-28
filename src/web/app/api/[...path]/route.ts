import type { NextRequest } from "next/server";
import { callBackend } from "@/lib/api/backend";
import { clearSession, readSession, refreshSession, saveSession } from "@/lib/session";

type Context = { params: Promise<{ path: string[] }> };

function errorResponse(status: number, code: string, title: string) {
  return Response.json({ status, code, title }, { status });
}

async function proxy(request: NextRequest, { params }: Context) {
  const { path } = await params;

  // Auth responses contain tokens, and those must never reach browser code.
  if (path[0] === "auth" || path.some((part) => part === "." || part === "..")) {
    return errorResponse(404, "NOT_FOUND", "Not Found");
  }

  const target = `/${path.map(encodeURIComponent).join("/")}${request.nextUrl.search}`;
  const body = request.method === "GET" ? undefined : await request.text();
  const { accessToken, refreshToken } = await readSession();
  const send = (token: string) => callBackend(target, { method: request.method, token, body });

  try {
    let response = accessToken ? await send(accessToken) : null;

    if (!response || response.status === 401) {
      const tokens = refreshToken ? await refreshSession(refreshToken) : null;
      if (!tokens) {
        await clearSession();
        return errorResponse(401, "UNAUTHORIZED", "Session expired");
      }
      await saveSession(tokens);
      response = await send(tokens.access_token);
    }

    return new Response(response.body, {
      status: response.status,
      headers: {
        "Content-Type": response.headers.get("Content-Type") ?? "application/json",
        "Cache-Control": "no-store",
      },
    });
  } catch (error) {
    console.error("API proxy failed", error);
    return errorResponse(502, "BACKEND_UNAVAILABLE", "The service is not responding");
  }
}

export { proxy as GET, proxy as POST, proxy as PATCH };
