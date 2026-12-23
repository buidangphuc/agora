export const AUTH_EVENT_COOKIE = "agora_auth_evt";

/** Readable by the page once, right after a login or a registration. */
export function authEventCookieOptions(secure: boolean) {
  return {
    maxAge: 60,
    sameSite: "lax",
    path: "/",
    httpOnly: false,
    secure,
  } as const;
}
