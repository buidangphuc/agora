/**
 * Exchanges a refresh token for a new access/refresh pair. server-only.
 * Uses its own transport: no bearer (the access token is expired or absent),
 * no anonymous fallback (a rejected refresh must surface), one 3 s attempt.
 */
import "server-only";

import { createPromiseClient } from "@connectrpc/connect";

import { AuthService } from "@fe-platform/contract/platform/identity/v1/identity_connect";
import { AuthResult } from "@fe-platform/contract/platform/identity/v1/identity_pb";

import type { ClientContext } from "./client-context";
import { gatewayTransport } from "./transport";

const REFRESH_TIMEOUT_MS = 3000;

export async function refreshSession(
  refreshToken: string,
  client?: ClientContext,
  requestId?: string,
): Promise<AuthResult> {
  const transport = gatewayTransport({
    client,
    requestId,
    timeoutMs: REFRESH_TIMEOUT_MS,
  });
  const res = await createPromiseClient(AuthService, transport).refreshSession({
    refreshToken,
  });
  return res.result ?? new AuthResult();
}
