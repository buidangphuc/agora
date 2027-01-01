"use server";

import { Code, ConnectError } from "@connectrpc/connect";
import { revalidatePath } from "next/cache";

import { imageSizeError } from "@/features/listing/domain/image";
import { sellerOrderError } from "@/features/order/refusals";
import {
  type ActionResult,
  GENERIC_ERROR_MESSAGE,
  fail,
  ok,
} from "@/lib/action-result";
import {
  type ListingPage,
  type ViewBundle,
  createBundle,
  listMyListings,
  setFeaturedListings,
} from "@/lib/gateway/listings";
import {
  type ViewOrderReturn,
  decideReturn,
  reportCashPaid,
} from "@/lib/gateway/orders";
import { requestPayout } from "@/lib/gateway/payment";
import {
  type QuoteAsk,
  type QuoteResult,
  quoteReturn,
  recordGoodsBack,
} from "@/lib/gateway/undos";
import { errorReason } from "@fe-platform/contract/errors";
import { orderErrorReason } from "@fe-platform/contract/order-errors";
import { ListingStatus } from "@fe-platform/contract/platform/listing/v1/listing_pb";
import {
  ReturnDecision,
  ReturnRejectReason,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import { PlanTier } from "@fe-platform/contract/platform/promotion/v1/promotion_pb";
import type { ViewShop } from "@fe-platform/contract/views/shops";

import {
  type ActivatedSubscription,
  type CreateCampaignInput,
  type ViewAdCampaign,
  cancelMyCampaign,
  cancelSubscription,
  createAdCampaign,
  createCampaign,
  createVoucher,
  deactivateMyShopVoucher,
  pauseAdCampaign,
  resumeAdCampaign,
  subscribe,
} from "@/lib/gateway/promotion";
import { getPrincipal } from "@/lib/gateway/session";
import {
  closeShop,
  createShop,
  getShopImageUploadUrl,
  reopenShop,
  updateShop,
} from "@/lib/gateway/shop-owner";
import {
  type DiscountType,
  VoucherScope,
} from "@fe-platform/contract/platform/promotion/v1/promotion_pb";
import { ShopTheme } from "@fe-platform/contract/platform/shop/v1/shop_pb";
import {
  type PayoutDetails,
  type PayoutResult,
  bankDetailsError,
} from "./domain/payout";
import {
  FEATURED_MAX,
  validateTagline,
  validateTheme,
} from "./domain/shopBranding";
import { validateShopName } from "./domain/shopName";
import {
  type ShopDraft,
  type ShopOpening,
  type ShopState,
  placeErrors,
} from "./domain/shopProfile";
import { shopRefusalText } from "./domain/shopRefusal";

// ── Wallet ──────────────────────────────────────────────────────────────────

const PAYOUT_REFUSALS = new Map([
  ["SELLER_VERIFICATION_REQUIRED", "Cần xác minh danh tính để rút tiền"],
  [
    "FUNDS_ON_HOLD",
    "Tiền của đơn hàng được giữ đến khi đơn hoàn tất và hết hạn trả hàng, chưa thể rút.",
  ],
  ["INSUFFICIENT_BALANCE", "Số dư không đủ để rút số tiền này."],
  ["SELLER_BANNED", "Tài khoản đã bị khoá nên không thể rút tiền."],
  ["BANK_NOT_SUPPORTED", "Ngân hàng này chưa được hỗ trợ."],
  [
    "PAYOUT_KEY_TAKEN",
    "Yêu cầu này đã được gửi với số tiền khác. Hãy tải lại trang và kiểm tra lịch sử rút tiền.",
  ],
]);
const PAYOUT_FAILED = "Yêu cầu rút tiền thất bại.";
const PAYOUT_VERIFY_RETRY =
  "Chưa kiểm tra được trạng thái xác minh, vui lòng thử lại sau";
const PAYOUT_UNANSWERED = "Chưa nhận được kết quả, vui lòng gửi lại.";
const DEFINITE_REFUSALS = new Set([
  Code.InvalidArgument,
  Code.AlreadyExists,
  Code.PermissionDenied,
  Code.Unauthenticated,
]);

function payoutFailure(err: unknown): PayoutResult {
  const code = err instanceof ConnectError ? err.code : Code.Unknown;
  const refusal = PAYOUT_REFUSALS.get(errorReason(err));
  if (refusal) return fail(refusal);
  if (code === Code.FailedPrecondition) return fail(PAYOUT_FAILED);
  if (DEFINITE_REFUSALS.has(code)) return fail(GENERIC_ERROR_MESSAGE);
  const error =
    code === Code.Unavailable ? PAYOUT_VERIFY_RETRY : PAYOUT_UNANSWERED;
  return { ok: false, error, unanswered: true };
}

export async function requestPayoutAction(
  sellerId: string,
  details: PayoutDetails,
  idempotencyKey: string,
): Promise<PayoutResult> {
  if (!Number.isFinite(details.amount) || details.amount <= 0) {
    return fail("Số tiền rút phải lớn hơn 0.");
  }
  const invalid = bankDetailsError(details);
  if (invalid) return fail(invalid);
  try {
    await requestPayout(sellerId, details, idempotencyKey);
  } catch (err: unknown) {
    return payoutFailure(err);
  }
  revalidatePath("/seller/wallet");
  return { ok: true };
}

// ── Returns (RMA) ───────────────────────────────────────────────────────────

/**
 * Run one call on a return. The page is revalidated on failure too, so it shows
 * the state the gateway reports.
 */
async function moveReturn<T>(
  orderId: string,
  move: () => Promise<T>,
  failed: (err: unknown) => string = sellerOrderError,
): Promise<ActionResult<T>> {
  try {
    return ok(await move());
  } catch (err: unknown) {
    if (err instanceof ConnectError && err.code === Code.PermissionDenied) {
      return fail("Bạn không có quyền thực hiện thao tác này.");
    }
    return fail(failed(err));
  } finally {
    revalidatePath(`/seller/orders/${orderId}`);
    revalidatePath("/seller/orders");
  }
}

export async function approveReturnAction(
  returnId: string,
  orderId: string,
): Promise<ActionResult<ViewOrderReturn>> {
  return moveReturn(orderId, () =>
    decideReturn(returnId, ReturnDecision.APPROVE),
  );
}

export async function rejectReturnAction(
  returnId: string,
  orderId: string,
  reason: ReturnRejectReason,
): Promise<ActionResult<ViewOrderReturn>> {
  if (
    reason === ReturnRejectReason.UNSPECIFIED ||
    ReturnRejectReason[reason] === undefined
  ) {
    return fail(GENERIC_ERROR_MESSAGE);
  }
  return moveReturn(orderId, () =>
    decideReturn(returnId, ReturnDecision.REJECT, reason),
  );
}

export async function refundReturnAction(
  returnId: string,
  orderId: string,
): Promise<ActionResult<ViewOrderReturn>> {
  return moveReturn(orderId, () =>
    decideReturn(returnId, ReturnDecision.REFUND_NOW),
  );
}

export async function quoteUndoAction(ask: QuoteAsk): Promise<QuoteResult> {
  try {
    return {
      status: "ok",
      quote: await quoteReturn(ask.orderId, ask.returnId),
    };
  } catch (err) {
    const { code } = ConnectError.from(err);
    const refused =
      (code === Code.FailedPrecondition || code === Code.InvalidArgument) &&
      orderErrorReason(err) !== "";
    return refused
      ? { status: "refused", error: sellerOrderError(err) }
      : { status: "unavailable" };
  }
}

export async function reportCashPaidAction(
  returnId: string,
  orderId: string,
): Promise<ActionResult<ViewOrderReturn>> {
  return moveReturn(orderId, () => reportCashPaid(returnId));
}

const NO_ANSWER_CODES = [Code.Unavailable, Code.DeadlineExceeded, Code.Unknown];

export async function recordGoodsBackAction(
  returnId: string,
  orderId: string,
  lines: { orderItemId: string; quantity: number }[],
): Promise<ActionResult> {
  const res = await moveReturn(
    orderId,
    () => recordGoodsBack(returnId, lines),
    (err) =>
      NO_ANSWER_CODES.includes(ConnectError.from(err).code)
        ? "Chưa nhận được kết quả. Vui lòng thử lại."
        : sellerOrderError(err),
  );
  return res.ok ? ok() : res;
}

// ── Plans ───────────────────────────────────────────────────────────────────

export async function subscribeAction(
  planId: string,
): Promise<
  { ok: true; data: ActivatedSubscription } | { ok: false; error: string }
> {
  let data: ActivatedSubscription;
  try {
    const res = await subscribe(planId);
    if (!res.ok) return fail("Đăng ký gói thất bại.");
    data = {
      ...res.subscription,
      tier: PlanTier[res.subscription.tier] as keyof typeof PlanTier,
    };
  } catch (err: unknown) {
    if (err instanceof ConnectError && err.code === Code.FailedPrecondition) {
      return fail("Số dư ví không đủ để trả gói này.");
    }
    return fail("Đăng ký gói thất bại.");
  }
  revalidatePath("/seller/plans");
  return { ok: true, data };
}

export async function cancelSubscriptionAction(): Promise<ActionResult> {
  try {
    await cancelSubscription();
  } catch {
    return fail("Hủy gia hạn thất bại.");
  }
  revalidatePath("/seller/plans");
  return ok();
}

// ── Listing bundles ─────────────────────────────────────────────────────────

export async function createBundleAction(
  title: string,
  listingIds: string[],
  bundlePrice: number,
): Promise<ActionResult<{ bundle: ViewBundle }>> {
  if (!title.trim()) return fail("Nhập tên combo.");
  if (listingIds.length < 2) return fail("Chọn ít nhất 2 sản phẩm cho combo.");
  if (!(bundlePrice > 0)) return fail("Giá combo phải lớn hơn 0.");
  if (!Number.isSafeInteger(bundlePrice)) {
    return fail("Giá combo phải là số nguyên.");
  }
  try {
    const bundle = await createBundle(title, listingIds, bundlePrice);
    revalidatePath("/seller/bundles");
    return ok({ bundle });
  } catch (err) {
    return fail(shopRefusalText(err) ?? GENERIC_ERROR_MESSAGE);
  }
}

// ── Sponsored ad campaigns ──────────────────────────────────────────────────

export async function createAdCampaignAction(
  listingId: string,
  budget: number,
  bid: number,
): Promise<ActionResult<{ campaign: ViewAdCampaign }>> {
  if (!listingId) return fail("Chọn sản phẩm cần quảng cáo.");
  if (!(budget > 0) || !(bid > 0)) {
    return fail("Ngân sách và giá thầu phải lớn hơn 0.");
  }
  if (bid < 500) return fail("Giá thầu tối thiểu là ₫500.");
  if (!Number.isSafeInteger(budget)) {
    return fail("Ngân sách phải là số nguyên.");
  }
  if (!Number.isSafeInteger(bid)) return fail("Giá thầu phải là số nguyên.");
  try {
    const campaign = await createAdCampaign(listingId, budget, bid);
    revalidatePath("/seller/ads");
    return ok({ campaign });
  } catch {
    return fail(GENERIC_ERROR_MESSAGE);
  }
}

async function moveCampaign(
  campaignId: string,
  op: (id: string) => Promise<ViewAdCampaign>,
  failure: string,
): Promise<ActionResult<{ campaign: ViewAdCampaign }>> {
  try {
    const campaign = await op(campaignId);
    revalidatePath("/seller/ads");
    return ok({ campaign });
  } catch (err: unknown) {
    if (err instanceof ConnectError) {
      if (err.code === Code.NotFound) return fail("Không tìm thấy chiến dịch.");
      if (err.code === Code.FailedPrecondition) {
        return fail(
          "Ngân sách còn lại thấp hơn giá thầu, không thể tiếp tục chạy.",
        );
      }
    }
    return fail(failure);
  }
}

export async function pauseAdCampaignAction(
  campaignId: string,
): Promise<ActionResult<{ campaign: ViewAdCampaign }>> {
  return moveCampaign(campaignId, pauseAdCampaign, "Tạm dừng thất bại.");
}

export async function resumeAdCampaignAction(
  campaignId: string,
): Promise<ActionResult<{ campaign: ViewAdCampaign }>> {
  return moveCampaign(campaignId, resumeAdCampaign, "Tiếp tục thất bại.");
}

// ── Shop profile ────────────────────────────────────────────────────────────

const FEATURED_OVER_PLAN =
  "Số sản phẩm nổi bật vượt quá giới hạn của gói hiện tại.";
const SHOP_CHANGED_ELSEWHERE =
  "Gian hàng vừa được thay đổi ở nơi khác. Hãy tải lại trang.";
const SHOP_PART = "thông tin gian hàng";
const FEATURED_PART = "sản phẩm nổi bật";

const THEME_VALUES = {
  default: ShopTheme.DEFAULT,
  dark: ShopTheme.DARK,
  festive: ShopTheme.FESTIVE,
};

export type SaveShopResult =
  | { ok: true; saved: ShopState }
  | { ok: false; error: string; saved: ShopState };

function shopRefusal(): string | null {
  const me = getPrincipal();
  if (!me) return "Bạn cần đăng nhập để cập nhật gian hàng.";
  if (!me.scopes.includes("listing.write")) {
    return "Bạn không có quyền cập nhật gian hàng.";
  }
  return null;
}

export async function openShopAction(
  input: ShopOpening,
): Promise<ActionResult> {
  const invalid =
    validateShopName(input.name) ?? Object.values(placeErrors(input))[0];
  if (invalid) return fail(invalid);
  const refused = shopRefusal();
  if (refused) return fail(refused);
  try {
    await createShop({
      name: input.name.trim(),
      province: input.province,
      wardCode: input.wardCode,
    });
  } catch {
    return fail("Chưa mở được gian hàng. Vui lòng thử lại.");
  }
  revalidatePath("/seller", "layout");
  return ok();
}

async function changeShopStatus(
  shopId: string,
  change: (id: string) => Promise<ViewShop>,
  failure: string,
): Promise<ActionResult<Pick<ViewShop, "status" | "suspendReason">>> {
  const refused = shopRefusal();
  if (refused) return fail(refused);
  try {
    const { status, suspendReason } = await change(shopId);
    revalidatePath("/seller", "layout");
    return ok({ status, suspendReason });
  } catch {
    return fail(failure);
  }
}

export async function closeShopAction(shopId: string) {
  return changeShopStatus(
    shopId,
    closeShop,
    "Chưa tạm đóng được cửa hàng. Vui lòng thử lại.",
  );
}

export async function reopenShopAction(shopId: string) {
  return changeShopStatus(
    shopId,
    reopenShop,
    "Chưa mở lại được cửa hàng. Vui lòng thử lại.",
  );
}

function invalidDraft(base: ShopState, next: ShopDraft): string | null {
  if (next.name !== base.name) {
    const invalid = validateShopName(next.name);
    if (invalid) return invalid;
  }
  if (next.tagline !== base.tagline) {
    const invalid = validateTagline(next.tagline);
    if (invalid) return invalid;
  }
  if (next.theme !== base.theme) {
    const invalid = validateTheme(next.theme);
    if (invalid) return invalid;
  }
  if (next.featured.length > FEATURED_MAX) return "Tối đa 6 sản phẩm nổi bật.";
  if (next.province !== base.province || next.wardCode !== base.wardCode) {
    return Object.values(placeErrors(next))[0] ?? null;
  }
  return null;
}

export async function updateShopAction(
  base: ShopState,
  next: ShopDraft,
): Promise<SaveShopResult> {
  const refused = invalidDraft(base, next) ?? shopRefusal();
  if (refused) return { ok: false, error: refused, saved: base };

  const name = next.name.trim();
  const tagline = next.tagline.trim();
  const moved =
    next.province !== base.province || next.wardCode !== base.wardCode;
  const patch = {
    ...(name !== base.name && { name }),
    ...(tagline !== base.tagline && { tagline }),
    ...(moved && { province: next.province, wardCode: next.wardCode }),
    ...(next.theme !== base.theme && { theme: THEME_VALUES[next.theme] }),
    ...(next.bannerKey !== undefined && { bannerKey: next.bannerKey }),
  };
  const patched = Object.keys(patch).length > 0;
  const featuredChanged =
    JSON.stringify(next.featured) !== JSON.stringify(base.featured);

  let saved = base;
  const failures: string[] = [];
  if (patched) {
    try {
      const { version } = await updateShop({
        shopId: base.shopId,
        expectedVersion: BigInt(base.version),
        ...patch,
      });
      saved = {
        ...saved,
        version,
        name,
        tagline,
        province: next.province,
        wardCode: next.wardCode,
        theme: next.theme,
      };
    } catch (err: unknown) {
      if (err instanceof ConnectError && err.code === Code.Aborted) {
        return { ok: false, error: SHOP_CHANGED_ELSEWHERE, saved: base };
      }
      failures.push(`Chưa lưu được ${SHOP_PART}: ${GENERIC_ERROR_MESSAGE}`);
    }
  }
  const shopSaved = patched && failures.length === 0;

  let featuredSaved = false;
  if (featuredChanged) {
    try {
      await setFeaturedListings(base.shopId, next.featured);
      saved = { ...saved, featured: next.featured };
      featuredSaved = true;
    } catch (err: unknown) {
      const why =
        errorReason(err) === "PLAN_FEATURED_LIMIT"
          ? FEATURED_OVER_PLAN
          : GENERIC_ERROR_MESSAGE;
      failures.push(`Chưa lưu được ${FEATURED_PART}: ${why}`);
    }
  }

  if (shopSaved || featuredSaved) revalidatePath("/seller", "layout");
  if (failures.length === 0) return { ok: true, saved };
  if (shopSaved) failures.push("Thông tin gian hàng đã được lưu.");
  if (featuredSaved) failures.push("Sản phẩm nổi bật đã được lưu.");
  return { ok: false, error: failures.join(" "), saved };
}

export async function getShopBannerUploadAction(
  shopId: string,
  contentType: string,
  sizeBytes: number,
): Promise<ActionResult<{ uploadUrl: string; imageKey: string }>> {
  const refused = imageSizeError(sizeBytes) ?? shopRefusal();
  if (refused) return fail(refused);
  try {
    return ok(await getShopImageUploadUrl(shopId, contentType, sizeBytes));
  } catch {
    return fail("Không xin được URL upload.");
  }
}

const SEARCH_QUERY_MAX = 100;
const SEARCH_PAGE_SIZE = 20;

export async function searchMyListingsAction(
  query: string,
): Promise<ActionResult<{ page: ListingPage }>> {
  const q = query.trim();
  if ([...q].length > SEARCH_QUERY_MAX) {
    return fail("Từ khóa tìm kiếm tối đa 100 ký tự.");
  }
  const me = getPrincipal();
  if (!me?.scopes.includes("listing.write")) {
    return fail("Bạn không có quyền xem danh sách sản phẩm.");
  }
  try {
    const page = await listMyListings({
      statuses: [ListingStatus.PUBLISHED],
      query: q,
      pageSize: SEARCH_PAGE_SIZE,
    });
    return ok({ page });
  } catch {
    return fail("Không tải được danh sách sản phẩm.");
  }
}

// ── Marketing hub (shop vouchers + flash-sale campaigns) ────────────────────

const MARKETING_PATH = "/seller/marketing";

function canWrite(): boolean {
  return Boolean(getPrincipal()?.scopes.includes("listing.write"));
}

const NO_WRITE = "Bạn không có quyền thực hiện thao tác này.";

export interface ShopVoucherInput {
  code: string;
  discountType: DiscountType;
  discountValue: number;
  minSpend: number;
  maxDiscount: number;
  quota: number;
  startsAt: Date;
  endsAt: Date;
}

export async function createShopVoucherAction(
  input: ShopVoucherInput,
): Promise<ActionResult> {
  if (!canWrite()) return fail(NO_WRITE);
  try {
    await createVoucher({ ...input, scope: VoucherScope.SHOP });
  } catch (err: unknown) {
    if (err instanceof ConnectError && err.code === Code.AlreadyExists) {
      return fail("Mã voucher đã tồn tại");
    }
    return fail(GENERIC_ERROR_MESSAGE);
  }
  revalidatePath(MARKETING_PATH);
  return ok();
}

export async function deactivateShopVoucherAction(
  voucherId: string,
): Promise<ActionResult> {
  if (!canWrite()) return fail(NO_WRITE);
  const res = await deactivateMyShopVoucher(voucherId);
  if (!res.ok) {
    if (res.code === "denied" || res.code === "not_found") {
      return fail("Không có quyền hoặc voucher không tồn tại");
    }
    return fail(GENERIC_ERROR_MESSAGE);
  }
  revalidatePath(MARKETING_PATH);
  return ok();
}

export async function createCampaignAction(
  input: CreateCampaignInput,
): Promise<ActionResult> {
  if (!canWrite()) return fail(NO_WRITE);
  const res = await createCampaign(input);
  if (!res.ok) {
    if (res.code === "denied") {
      return fail("Không có quyền tạo flash sale cho sản phẩm này");
    }
    return fail(GENERIC_ERROR_MESSAGE);
  }
  revalidatePath(MARKETING_PATH);
  return ok();
}

export async function cancelCampaignAction(
  campaignId: string,
): Promise<ActionResult> {
  if (!canWrite()) return fail(NO_WRITE);
  const res = await cancelMyCampaign(campaignId);
  if (!res.ok) {
    if (res.code === "denied" || res.code === "not_found") {
      return fail("Không có quyền hoặc flash sale không tồn tại");
    }
    if (res.code === "failed_precondition") {
      revalidatePath(MARKETING_PATH);
      return fail("Flash sale đã bắt đầu, không thể huỷ");
    }
    return fail(GENERIC_ERROR_MESSAGE);
  }
  revalidatePath(MARKETING_PATH);
  return ok();
}
