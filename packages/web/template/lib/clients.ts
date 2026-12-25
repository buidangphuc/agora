import "server-only";

import { createClients } from "@fe-platform/contract";
import { AnalyticsQueryService } from "@fe-platform/contract/platform/analytics/v1/analytics_connect";
import {
  AddressService,
  AuthService,
  PublicProfileService,
  SessionService,
} from "@fe-platform/contract/platform/identity/v1/identity_connect";
import { ListingService } from "@fe-platform/contract/platform/listing/v1/listing_connect";
import {
  CartService,
  OrderService,
} from "@fe-platform/contract/platform/order/v1/order_connect";
import { PaymentService } from "@fe-platform/contract/platform/payment/v1/payment_connect";
import { SearchService } from "@fe-platform/contract/platform/search/v1/search_connect";
import {
  type GatewayTransportOptions,
  gatewayTransport,
} from "@fe-platform/gateway-server";

const SERVICES = {
  listing: ListingService,
  search: SearchService,
  cart: CartService,
  order: OrderService,
  payment: PaymentService,
  auth: AuthService,
  session: SessionService,
  address: AddressService,
  publicProfile: PublicProfileService,
  analytics: AnalyticsQueryService,
};

export function createGatewayClients(opts: GatewayTransportOptions = {}) {
  return createClients(SERVICES, gatewayTransport(opts));
}
