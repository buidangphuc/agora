import {
  type HeaderReader,
  cookieOptions,
  defineSession,
  isSecureRequest as platformIsSecureRequest,
} from "@fe-platform/session";

export const buyerSession = defineSession("buyer");

export const SESSION_COOKIE = buyerSession.cookies.access;
export const REFRESH_COOKIE = buyerSession.cookies.refresh;

export function isSecureRequest(headers: HeaderReader): boolean {
  return platformIsSecureRequest(headers);
}

export function accessCookieOptions(secure: boolean) {
  return cookieOptions(buyerSession, "access", secure);
}

export function refreshCookieOptions(secure: boolean) {
  return cookieOptions(buyerSession, "refresh", secure);
}
