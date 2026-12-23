import "server-only";

import { makeClients } from "./client.js";
import { getToken } from "./session.js";

// gateway builds request-scoped clients carrying the caller's session token.
export function gateway() {
  return makeClients(getToken());
}

// Public reads: retry once without the bearer if the gateway rejects a stale
// session (it answers Unauthenticated to any invalid token, even on public RPCs).
export function publicGateway() {
  return makeClients(getToken(), { anonymousFallback: true });
}
