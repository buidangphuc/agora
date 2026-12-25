/**
 * Server-only gateway module for promotion (VoucherService + FlashSaleService),
 * reached — like every other domain — ONLY through the gateway (ARCHITECTURE Rule 1).
 * A per-request client is built from the caller's httpOnly `session` cookie, mirroring
 * orders.ts / cart.ts. No business logic lives here: discounts are computed by
 * promotion; this module just forwards and maps proto → plain view types.
 */
import "server-only";

import { VoucherRefusal } from "@fe-platform/contract/platform/promotion/v1/voucher_refusal_pb";

import {
  discountTypeText,
  voucherScopeText,
} from "@fe-platform/contract/views/vouchers";

import { Timestamp } from "@bufbuild/protobuf";
import { createPromiseClient } from "@connectrpc/connect";

import { formatDate } from "@/domain/dateTime";
import {
  FlashSaleService,
  SponsoredService,
  VoucherService,
} from "@fe-platform/contract/platform/promotion/v1/promotion_connect";
import {
  DiscountType,
  type FlashSaleCampaign,
  type Voucher,
  VoucherKind,
  VoucherScope,
} from "@fe-platform/contract/platform/promotion/v1/promotion_pb";

import { gatewayTransport } from "@fe-platform/gateway-server";
import { getPrincipal, getToken } from "./session.js";

// Build the promotion clients per request with the caller's bearer, using the
// same single gateway hop as client.ts (kept local so promotion stays a
// self-contained gateway module).
function promotion() {
  const transport = gatewayTransport({ token: getToken() });
  return {
    voucher: createPromiseClient(VoucherService, transport),
    flashSale: createPromiseClient(FlashSaleService, transport),
    sponsored: createPromiseClient(SponsoredService, transport),
  };
}

export { DiscountType, VoucherKind, VoucherScope };

export interface ViewVoucher {
  id: string;
  code: string;
  scope: VoucherScope;
  scopeText: string;
  sellerId: string;
  discountType: DiscountType;
  discountTypeText: string;
  discountValue: number;
  minSpend: number;
  maxDiscount: number;
  quota: number;
  used: number;
  startsAt: string;
  endsAt: string;
  kind: VoucherKind;
  ownerUserId: string;
  savable: boolean;
  saved: boolean;
}

export interface VoucherPreview {
  valid: boolean;
  refusal: VoucherRefusal;
  discountAmount: number;
  voucherId: string;
}

export interface ViewFlashSale {
  active: boolean;
  campaign?: ViewFlashSaleCampaign;
}

export interface ViewFlashSaleCampaign {
  id: string;
  listingId: string;
  variantId: string;
  salePrice: number;
  stockCap: number;
  perBuyerLimit: number;
  stockSold: number;
  remaining: number;
}

export interface ViewFlashSaleStock {
  remaining: number;
  stockCap: number;
}

function tsToString(ts?: Timestamp): string {
  if (!ts) return "";
  return formatDate(Number(ts.seconds) * 1000);
}

function isSavable(v: Voucher): boolean {
  const now = Date.now();
  return (
    v.active &&
    v.ownerUserId === "" &&
    (v.quota === 0n || v.used < v.quota) &&
    (!v.startsAt || v.startsAt.toDate().getTime() <= now) &&
    (!v.endsAt || v.endsAt.toDate().getTime() > now)
  );
}

function mapVoucher(v: Voucher): ViewVoucher {
  return {
    id: v.id,
    code: v.code,
    scope: v.scope,
    scopeText: voucherScopeText(v.scope),
    sellerId: v.sellerId,
    discountType: v.discountType,
    discountTypeText: discountTypeText(v.discountType),
    discountValue: Number(v.discountValue),
    minSpend: Number(v.minSpend),
    maxDiscount: Number(v.maxDiscount),
    quota: Number(v.quota),
    used: Number(v.used),
    startsAt: tsToString(v.startsAt),
    endsAt: tsToString(v.endsAt),
    kind: v.kind,
    ownerUserId: v.ownerUserId,
    savable: isSavable(v),
    saved: v.saved,
  };
}

function mapCampaign(c: FlashSaleCampaign): ViewFlashSaleCampaign {
  const cap = Number(c.stockCap);
  const sold = Number(c.stockSold);
  return {
    id: c.id,
    listingId: c.listingId,
    variantId: c.variantId,
    salePrice: Number(c.salePrice),
    stockCap: cap,
    perBuyerLimit: Number(c.perBuyerLimit),
    stockSold: sold,
    remaining: Math.max(0, cap - sold),
  };
}

/**
 * Preview the discount for a voucher code before the order is placed. Mirrors the
 * checkout seam: ValidateAndReserve is idempotent on reservation_id, so a stable
 * per-(buyer, code) preview id lets the buyer re-apply without reserving twice.
 * The order saga performs its own authoritative reserve→commit/release later.
 */
export async function previewVoucher(
  code: string,
  cartSubtotal: number,
  sellerId?: string,
): Promise<VoucherPreview> {
  const me = getPrincipal();
  const buyerId = me?.id ?? "";
  const reservationId = `preview:${buyerId}:${code.trim().toUpperCase()}`;
  try {
    const res = await promotion().voucher.validateAndReserve({
      reservationId,
      code: code.trim(),
      buyerId,
      cartSubtotal: BigInt(Math.max(0, Math.round(cartSubtotal))),
      sellerId: sellerId ?? "",
    });
    return {
      valid: res.valid,
      refusal: res.refusal,
      discountAmount: Number(res.discountAmount),
      voucherId: res.voucherId,
    };
  } catch {
    return {
      valid: false,
      refusal: VoucherRefusal.UNAVAILABLE,
      discountAmount: 0,
      voucherId: "",
    };
  }
}

export async function listVouchers(sellerId?: string): Promise<ViewVoucher[]> {
  try {
    const res = await promotion().voucher.listVouchers({
      sellerId: sellerId ?? "",
    });
    return res.vouchers.map(mapVoucher);
  } catch {
    return [];
  }
}

export type MyVouchersResult =
  | { ok: true; vouchers: ViewVoucher[] }
  | { ok: false };

export async function listMyVouchers(): Promise<MyVouchersResult> {
  if (!getPrincipal()) return { ok: true, vouchers: [] };
  try {
    const res = await promotion().voucher.listMyVouchers(
      {},
      { signal: AbortSignal.timeout(2000) },
    );
    return { ok: true, vouchers: res.vouchers.map(mapVoucher) };
  } catch {
    return { ok: false };
  }
}

const SAVE_TIMEOUT_MS = 5000;

export async function saveVoucher(voucherId: string): Promise<void> {
  await promotion().voucher.saveVoucher(
    { voucherId },
    { timeoutMs: SAVE_TIMEOUT_MS },
  );
}

export async function unsaveVoucher(voucherId: string): Promise<void> {
  await promotion().voucher.unsaveVoucher(
    { voucherId },
    { timeoutMs: SAVE_TIMEOUT_MS },
  );
}

export async function getActiveFlashSale(
  listingId: string,
): Promise<ViewFlashSale> {
  try {
    const res = await promotion().flashSale.getActiveFlashSale({ listingId });
    return {
      active: res.active,
      campaign: res.campaign ? mapCampaign(res.campaign) : undefined,
    };
  } catch {
    return { active: false };
  }
}

export async function getFlashSaleStock(
  campaignId: string,
): Promise<ViewFlashSaleStock> {
  const res = await promotion().flashSale.getFlashSaleStock({ campaignId });
  return {
    remaining: Number(res.remaining),
    stockCap: Number(res.stockCap),
  };
}

export interface SponsoredSlotView {
  listingId: string;
  campaignId: string;
  impressionToken: string;
}

export async function listSponsoredSlotSet(input: {
  placement: string;
  categoryId: string;
  limit: number;
}): Promise<SponsoredSlotView[]> {
  try {
    const res = await promotion().sponsored.listSponsoredSlots({
      placement: input.placement,
      categoryId: input.categoryId,
      limit: input.limit,
    });
    return res.slots.map((s) => ({
      listingId: s.listingId,
      campaignId: s.campaignId,
      impressionToken: s.impressionToken,
    }));
  } catch {
    return [];
  }
}

export interface AdClickResult {
  listingId: string;
  charged: boolean;
}

export async function recordAdClick(
  impressionToken: string,
): Promise<AdClickResult> {
  const res = await promotion().sponsored.recordAdClick({ impressionToken });
  return { listingId: res.listingId, charged: res.charged };
}
