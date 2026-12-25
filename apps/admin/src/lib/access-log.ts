import type { NextRequest } from "next/server";

export function logAccess(req: NextRequest, requestId: string): void {
  console.log(`${req.method} ${req.nextUrl.pathname} request_id=${requestId}`);
}
