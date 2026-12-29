import type { NextRequest } from "next/server";

const CUSTOMER_PATH = /^\/admin\/customers\/[^/]+/;

export function logAccess(req: NextRequest, requestId: string): void {
  const path = req.nextUrl.pathname.replace(
    CUSTOMER_PATH,
    "/admin/customers/[userId]",
  );
  console.log(`${req.method} ${path} request_id=${requestId}`);
}
