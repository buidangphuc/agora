import { isUsableToken } from "@fe-platform/session";
import { type UnsafeUnwrappedCookies, cookies } from "next/headers";

export function readSessionToken(cookieName: string): string | undefined {
  const raw = (cookies() as unknown as UnsafeUnwrappedCookies).get(
    cookieName,
  )?.value;
  return raw && isUsableToken(raw) ? raw : undefined;
}
