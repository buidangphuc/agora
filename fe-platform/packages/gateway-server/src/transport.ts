import type { Transport } from "@connectrpc/connect";
import { createConnectTransport } from "@connectrpc/connect-node";

import {
  type RequestContext,
  anonymousFallbackInterceptor,
  authInterceptor,
} from "./auth";
import { gatewayConfig } from "./config";

export interface GatewayTransportOptions extends RequestContext {
  anonymousFallback?: boolean;
  timeoutMs?: number;
}

export function gatewayTransport({
  anonymousFallback,
  timeoutMs,
  ...context
}: GatewayTransportOptions = {}): Transport {
  return createConnectTransport({
    baseUrl: gatewayConfig.gatewayUrl,
    httpVersion: "1.1",
    ...(timeoutMs === undefined ? {} : { defaultTimeoutMs: timeoutMs }),
    interceptors: [
      authInterceptor(context),
      ...(anonymousFallback ? [anonymousFallbackInterceptor()] : []),
    ],
  });
}
