import "server-only";

import { createClients } from "@fe-platform/contract";
import { AuthService } from "@fe-platform/contract/platform/identity/v1/identity_connect";
import { LogisticsService } from "@fe-platform/contract/platform/logistics/v1/logistics_connect";
import {
  type ClientContext,
  gatewayTransport,
} from "@fe-platform/gateway-server";

const SERVICES = { auth: AuthService, logistics: LogisticsService };

export function makeClients(
  token?: string,
  opts: { client?: ClientContext } = {},
) {
  return createClients(SERVICES, gatewayTransport({ token, ...opts }));
}
