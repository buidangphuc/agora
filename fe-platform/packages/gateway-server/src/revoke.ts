/**
 * Best-effort server-side revoke of the caller's own session on logout.
 * server-only. Own transport: bearer = the (possibly freshly refreshed) access
 * token, one 3 s attempt. The sid is read from the JWT payload without a
 * signature check (the gateway is the verification point).
 */
import "server-only";

import { createPromiseClient } from "@connectrpc/connect";

import { SessionService } from "@fe-platform/contract/platform/identity/v1/identity_connect";

import type { ClientContext } from "./client-context";
import { gatewayTransport } from "./transport";

const REVOKE_TIMEOUT_MS = 3000;

/** The `sid` claim of a JWT, or undefined (legacy token / malformed). */
export function sessionIdOf(token: string): string | undefined {
  try {
    const payload = token.split(".")[1];
    if (!payload) return undefined;
    const claims = JSON.parse(
      Buffer.from(payload, "base64url").toString("utf8"),
    );
    return typeof claims?.sid === "string" && claims.sid
      ? claims.sid
      : undefined;
  } catch {
    return undefined;
  }
}

export async function revokeOwnSession(
  sessionId: string,
  token: string,
  client?: ClientContext,
): Promise<void> {
  const transport = gatewayTransport({
    token,
    client,
    timeoutMs: REVOKE_TIMEOUT_MS,
  });
  await createPromiseClient(SessionService, transport).revokeSession({
    sessionId,
  });
}
