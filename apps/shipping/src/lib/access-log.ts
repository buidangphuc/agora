import type { NextRequest } from "next/server";

const PARCEL_PATH = /^\/parcels\/[^/]+/i;

export function logAccess(req: NextRequest, requestId: string): void {
  const path = req.nextUrl.pathname.replace(PARCEL_PATH, "/parcels/[code]");
  console.log(`${req.method} ${path} request_id=${requestId}`);
}
