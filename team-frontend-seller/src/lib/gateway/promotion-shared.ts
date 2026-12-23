import "server-only";

import type { Timestamp } from "@bufbuild/protobuf";
import { createPromiseClient } from "@connectrpc/connect";
import { createConnectTransport } from "@connectrpc/connect-node";

import { formatDate } from "@/domain/dateTime";
import {
  FlashSaleService,
  SponsoredService,
  SubscriptionService,
  VoucherService,
} from "@/generated/platform/promotion/v1/promotion_connect.js";

import { authInterceptor } from "./auth.js";
import { gatewayConfig } from "./config.js";
import { getToken } from "./session.js";

// Build the promotion clients per request with the caller's bearer, using the
// same single gateway hop as client.ts (kept local so promotion stays a
// self-contained gateway module).
export function promotion() {
  const transport = createConnectTransport({
    baseUrl: gatewayConfig.gatewayUrl,
    httpVersion: "1.1",
    interceptors: [authInterceptor({ token: getToken() })],
  });
  return {
    voucher: createPromiseClient(VoucherService, transport),
    flashSale: createPromiseClient(FlashSaleService, transport),
    subscription: createPromiseClient(SubscriptionService, transport),
    sponsored: createPromiseClient(SponsoredService, transport),
  };
}

export function tsToString(ts?: Timestamp): string {
  if (!ts) return "";
  return formatDate(Number(ts.seconds) * 1000);
}

export function tsToIso(ts?: Timestamp): string {
  return ts ? new Date(tsMs(ts)).toISOString() : "";
}

export function tsMs(ts?: Timestamp): number {
  return ts ? Number(ts.seconds) * 1000 + Math.floor(ts.nanos / 1e6) : 0;
}
