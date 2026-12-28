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
import { AnalyticsQueryService } from "@fe-platform/contract/platform/analytics/v1/analytics_connect";
import { AuditService } from "@fe-platform/contract/platform/audit/v1/audit_connect";
import { ChatService } from "@fe-platform/contract/platform/chat/v1/chat_connect";
import { EngagementService } from "@fe-platform/contract/platform/engagement/v1/engagement_connect";
import {
  EvalAdminService,
  LabelingService,
} from "@fe-platform/contract/platform/eval/v1/eval_connect";
import {
  AccountAdminService,
  AddressService,
  AuthService,
  StaffService,
} from "@fe-platform/contract/platform/identity/v1/identity_connect";
import { ListingService } from "@fe-platform/contract/platform/listing/v1/listing_connect";
import {
  CartService,
  OrderService,
} from "@fe-platform/contract/platform/order/v1/order_connect";
import { PaymentService } from "@fe-platform/contract/platform/payment/v1/payment_connect";
import {
  FlashSaleService,
  SubscriptionService,
  VoucherService,
} from "@fe-platform/contract/platform/promotion/v1/promotion_connect";
import { XuService } from "@fe-platform/contract/platform/promotion/v1/xu_connect";
import { RecommendationService } from "@fe-platform/contract/platform/recommendation/v1/recommendation_connect";
import { ReferralService } from "@fe-platform/contract/platform/referral/v1/referral_connect";
import { SearchService } from "@fe-platform/contract/platform/search/v1/search_connect";
import { ShopService } from "@fe-platform/contract/platform/shop/v1/shop_connect";
import { VerificationService } from "@fe-platform/contract/platform/verification/v1/verification_connect";

const SERVICES = {
  search: SearchService,
  listing: ListingService,
  shop: ShopService,
  auth: AuthService,
  address: AddressService,
  accountAdmin: AccountAdminService,
  staff: StaffService,
  engagement: EngagementService,
  cart: CartService,
  order: OrderService,
  payment: PaymentService,
  chat: ChatService,
  ai: AIService,
  recommendation: RecommendationService,
  audit: AuditService,
  analytics: AnalyticsQueryService,
  voucher: VoucherService,
  flashSale: FlashSaleService,
  subscription: SubscriptionService,
  xu: XuService,
  referral: ReferralService,
  verification: VerificationService,
  labeling: LabelingService,
  evalAdmin: EvalAdminService,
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
