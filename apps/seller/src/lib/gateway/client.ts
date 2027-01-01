/**
 * Connect clients to the Gateway — the frontend's ONLY outbound path (Rule 1).
 * server-only. Clients are built per request with the caller's token (from the
 * session cookie) so the bearer is scoped to the request, never a process
 * singleton and never shipped to the browser.
 */
import "server-only";

import { createClients } from "@fe-platform/contract";
import {
  type ClientContext,
  gatewayTransport,
} from "@fe-platform/gateway-server";

import { AIService } from "@fe-platform/contract/platform/ai/v1/ai_connect";
import { AuditService } from "@fe-platform/contract/platform/audit/v1/audit_connect";
import { ChatService } from "@fe-platform/contract/platform/chat/v1/chat_connect";
import { EngagementService } from "@fe-platform/contract/platform/engagement/v1/engagement_connect";
import {
  AccountAdminService,
  AddressService,
  AuthService,
} from "@fe-platform/contract/platform/identity/v1/identity_connect";
import { ListingService } from "@fe-platform/contract/platform/listing/v1/listing_connect";
import { LogisticsService } from "@fe-platform/contract/platform/logistics/v1/logistics_connect";
import { NotificationService } from "@fe-platform/contract/platform/notification/v1/notification_connect";
import {
  CartService,
  OrderService,
} from "@fe-platform/contract/platform/order/v1/order_connect";
import { PaymentService } from "@fe-platform/contract/platform/payment/v1/payment_connect";
import { RecommendationService } from "@fe-platform/contract/platform/recommendation/v1/recommendation_connect";
import { SearchService } from "@fe-platform/contract/platform/search/v1/search_connect";

import { ShopService } from "@fe-platform/contract/platform/shop/v1/shop_connect";

const SERVICES = {
  search: SearchService,
  shop: ShopService,
  listing: ListingService,
  auth: AuthService,
  address: AddressService,
  accountAdmin: AccountAdminService,
  engagement: EngagementService,
  cart: CartService,
  order: OrderService,
  logistics: LogisticsService,
  payment: PaymentService,
  notification: NotificationService,
  chat: ChatService,
  ai: AIService,
  recommendation: RecommendationService,
  audit: AuditService,
};

// makeClients builds the typed gateway clients, attaching `token` as the bearer
// (omit for anonymous calls — the gateway grants public scopes). The gateway
// rejects a bearer it cannot verify with Unauthenticated, even on public RPCs;
// public read call-sites pass `{ anonymousFallback: true }` to retry once without
// the bearer, so a stale session degrades to anonymous browsing.
//
// `client` carries the browser's IP / user agent for the calls that create a
// session (login, register) — see client-context.ts.
export function makeClients(
  token?: string,
  opts: { anonymousFallback?: boolean; client?: ClientContext } = {},
) {
  return createClients(SERVICES, gatewayTransport({ token, ...opts }));
}
