import "server-only";

import { toApiError } from "@fe-platform/contract";
import {
  type Attempt,
  cookieNames,
  cookieOptions,
  createSessionServer,
  defineSession,
  deletedCookie,
  hasScopes,
  isSecureRequest,
} from "@fe-platform/session";
import { cookies, headers } from "next/headers";
import { redirect } from "next/navigation";

import { makeClients } from "./clients";

export const shippingSession = defineSession("shipping");

export const EDIT_SCOPE = "shipment.edit";

export const sessions = createSessionServer(shippingSession, (token) =>
  makeClients(token),
);

export const hasViewScope = (scopes: readonly string[]) =>
  hasScopes({ scopes: [...scopes] }, shippingSession.requiredScopes);

async function mustChangeCookie() {
  const secure = isSecureRequest(await headers());
  const { access } = cookieNames(shippingSession, secure);
  return { name: `${access}.mcp`, secure };
}

export async function mustChangePassword(): Promise<boolean> {
  const { name } = await mustChangeCookie();
  return (await cookies()).get(name)?.value === "1";
}

export async function setMustChangePassword(flag: boolean): Promise<void> {
  const { name, secure } = await mustChangeCookie();
  const jar = await cookies();
  if (flag) {
    jar.set(name, "1", cookieOptions(shippingSession, "refresh", secure));
  } else {
    jar.delete(deletedCookie(name, secure));
  }
}

export async function enter(next: string): Promise<void> {
  await sessions.requireSession(next);
  if (await mustChangePassword()) redirect("/change-password");
}

export async function attempt<T>(
  next: string,
  fn: (clients: ReturnType<typeof makeClients>) => Promise<T>,
): Promise<Attempt<T>> {
  let revoked = false;
  try {
    return await sessions.attempt(next, async (clients) => {
      try {
        return await fn(clients);
      } catch (err) {
        revoked = toApiError(err).kind === "unauthenticated";
        throw err;
      }
    });
  } catch (err) {
    if (revoked) {
      redirect(`/login?${new URLSearchParams({ next, expired: "1" })}`);
    }
    throw err;
  }
}

export async function load<T>(
  next: string,
  fn: (clients: ReturnType<typeof makeClients>) => Promise<T>,
): Promise<Attempt<T>> {
  await enter(next);
  return attempt(next, fn);
}

export async function canEdit(): Promise<boolean> {
  const principal = await sessions.getPrincipal();
  return hasScopes(principal, [EDIT_SCOPE]);
}
