import { clientContextFrom, refreshSession } from "@fe-platform/gateway-server";
import {
  createSessionMiddleware,
  defineSession,
  newRequestId,
} from "@fe-platform/session";
import type { NextRequest } from "next/server";

import { logAccess } from "@/lib/access-log";

const session = createSessionMiddleware(defineSession("shipping"), {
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

export async function middleware(req: NextRequest) {
  const requestId = newRequestId();
  logAccess(req, requestId);
  return session(req, requestId);
}

export const config = {
  runtime: "nodejs",
  matcher: ["/((?!_next/static|_next/image|favicon.ico|robots.txt).*)"],
};
