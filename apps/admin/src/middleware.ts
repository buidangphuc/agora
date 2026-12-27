import { createSessionMiddleware, newRequestId } from "@fe-platform/session";
import { NextResponse } from "next/server";
import type { NextRequest } from "next/server";

import { guardPath, startPageFor } from "@/domain/areas";

import { logAccess } from "@/lib/access-log";
import { refreshSession } from "@/lib/gateway/refresh";
import { adminSession, sessionCookieNames } from "@/lib/gateway/session-cookie";
import { clientContextFrom } from "@fe-platform/gateway-server";

const session = createSessionMiddleware(adminSession, {
  refresh: async (refreshToken, client, requestId) => {
    const result = await refreshSession(refreshToken, client, requestId);
    return {
      token: result.token,
      refreshToken: result.refreshToken || undefined,
    };
  },
  clientContext: clientContextFrom,
  pathnameHeader: "x-pathname",
});

function scopesOf(token: string | undefined): string[] | null {
  if (!token) return null;
  const parts = token.split(".");
  if (parts.length !== 3) return null;
  try {
    const payload = JSON.parse(
      Buffer.from(
        parts[1].replace(/-/g, "+").replace(/_/g, "/"),
        "base64",
      ).toString("utf8"),
    ) as { scopes?: string[]; exp?: number };
    if (payload.exp && Date.now() / 1000 > payload.exp) return null;
    return Array.isArray(payload.scopes) ? payload.scopes : [];
  } catch {
    return null;
  }
}

export async function middleware(req: NextRequest) {
  const requestId = newRequestId();
  logAccess(req, requestId);
  const res = await session(req, requestId);
  const name = sessionCookieNames(req.headers).access;
  const token = res.cookies.get(name)?.value || req.cookies.get(name)?.value;
  const scopes = scopesOf(token);
  if (!scopes) return res;
  const { pathname } = req.nextUrl;
  const api = pathname.startsWith("/api/");
  if (scopes.length === 0 && !api) return res;
  const access = guardPath(pathname, scopes);
  if (access === "allow") return res;
  const target = {
    home: startPageFor(scopes) ?? "/no-permission",
    deny: "/forbidden",
    unassigned: "/no-permission",
  }[access];
  const denied = api
    ? NextResponse.json({ error: "forbidden" }, { status: 403 })
    : NextResponse.redirect(new URL(target, req.url));
  for (const cookie of res.cookies.getAll()) {
    denied.cookies.set(cookie);
  }
  return denied;
}

export const config = {
  runtime: "nodejs",
  matcher: ["/((?!_next/static|_next/image|favicon.ico|robots.txt).*)"],
};
