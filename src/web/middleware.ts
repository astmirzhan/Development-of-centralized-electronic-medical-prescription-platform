import { type NextRequest, NextResponse } from "next/server";
import { ACCESS_COOKIE, REFRESH_COOKIE } from "@/lib/session-cookies";

// Only checks that a session exists. Roles are checked by the pages themselves.
export function middleware(request: NextRequest) {
  // A redirected form post is lost, and server actions check the session themselves.
  if (request.method !== "GET") return NextResponse.next();

  // The access cookie lives as long as its token, so no cookie means it expired.
  if (request.cookies.has(ACCESS_COOKIE)) return NextResponse.next();

  const url = request.nextUrl.clone();
  url.search = "";
  if (request.cookies.has(REFRESH_COOKIE)) {
    url.pathname = "/session/refresh";
    url.searchParams.set("next", request.nextUrl.pathname + request.nextUrl.search);
  } else {
    url.pathname = "/login";
  }
  return NextResponse.redirect(url);
}

export const config = {
  matcher: ["/", "/403", "/(doctor|pharmacist|patient|admin)/:path*"],
};
