import "server-only";

import { createClients } from "@fe-platform/contract";
import { AuthService } from "@fe-platform/contract/platform/identity/v1/identity_connect";
import { LogisticsService } from "@fe-platform/contract/platform/logistics/v1/logistics_connect";
import { OrderService } from "@fe-platform/contract/platform/order/v1/order_connect";
import { ShopService } from "@fe-platform/contract/platform/shop/v1/shop_connect";
import {
  type ClientContext,
  gatewayTransport,
} from "@fe-platform/gateway-server";

const SERVICES = {
  auth: AuthService,
  logistics: LogisticsService,
  order: OrderService,
  shop: ShopService,
};

export function makeClients(
  token?: string,
  opts: { client?: ClientContext } = {},
) {
  return createClients(SERVICES, gatewayTransport({ token, ...opts }));
}
