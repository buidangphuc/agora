import { readFileSync } from "node:fs";
import { join } from "node:path";

import { Code, ConnectError } from "@connectrpc/connect";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { loginAction } from "@/features/auth/actions";
import { saveListingAction } from "@/features/listing/actions";
import { replyToReviewAction } from "@/features/reviews/actions";
import {
  cancelSubscriptionAction,
  createAdCampaignAction,
  createBundleAction,
  createCampaignAction,
  createShopVoucherAction,
  requestPayoutAction,
  subscribeAction,
  updateShopAction,
} from "@/features/seller/actions";
import { markNotificationReadAction } from "@/features/seller/notificationActions";
import { submitKycAction } from "@/features/seller/verification/actions";
import { GENERIC_ERROR_MESSAGE } from "@/lib/action-result";
import { makeClients } from "@/lib/gateway/client";
import {
  createBundle,
  createListing,
  setFeaturedListings,
} from "@/lib/gateway/listings";
import { markNotificationRead } from "@/lib/gateway/notification";
import { requestPayout } from "@/lib/gateway/payment";
import {
  cancelSubscription,
  createAdCampaign,
  createVoucher,
  subscribe,
} from "@/lib/gateway/promotion";
import { promotion } from "@/lib/gateway/promotion-shared";
import { replyToReview } from "@/lib/gateway/reviews";
import { getPrincipal } from "@/lib/gateway/session";
import { submitKyc } from "@/lib/gateway/verification";
import { ErrorInfo } from "@fe-platform/contract/errors";
import { KycDocumentType } from "@fe-platform/contract/platform/verification/v1/verification_pb";

import { sellerOrderError } from "./refusals";

vi.mock("next/headers", () => ({
  cookies: vi.fn(),
  headers: () => new Headers(),
}));
vi.mock("@/lib/gateway/client", () => ({ makeClients: vi.fn() }));
vi.mock("@/lib/gateway/ai", () => ({ magicListing: vi.fn() }));
vi.mock("@/lib/gateway/listings", () => ({
  createBundle: vi.fn(),
  createListing: vi.fn(),
  setFeaturedListings: vi.fn(),
}));
vi.mock("@/lib/gateway/shop-owner", () => ({ updateShop: vi.fn() }));
vi.mock("@/lib/gateway/orders", () => ({
  decideReturn: vi.fn(),
  reportCashPaid: vi.fn(),
}));
vi.mock("@/lib/gateway/payment", () => ({ requestPayout: vi.fn() }));
vi.mock("@/lib/gateway/promotion-shared", () => ({
  promotion: vi.fn(),
  tsMs: vi.fn(),
  tsToIso: vi.fn(),
}));
vi.mock("@/lib/gateway/promotion", async () => ({
  createCampaign: (
    await vi.importActual<typeof import("@/lib/gateway/promotion-marketing")>(
      "@/lib/gateway/promotion-marketing",
    )
  ).createCampaign,
  cancelSubscription: vi.fn(),
  createAdCampaign: vi.fn(),
  createVoucher: vi.fn(),
  subscribe: vi.fn(),
}));
vi.mock("@/lib/gateway/verification", () => ({ submitKyc: vi.fn() }));
vi.mock("@/lib/gateway/notification", () => ({
  markNotificationRead: vi.fn(),
}));
vi.mock("next/cache", () => ({ revalidatePath: vi.fn() }));
vi.mock("@/lib/gateway/reviews", () => ({ replyToReview: vi.fn() }));
vi.mock("@/lib/gateway/session", () => ({ getPrincipal: vi.fn() }));

interface RefusalRow {
  domain: string;
  reason: string;
  code: keyof typeof Code;
  audience: string[];
}

const table: RefusalRow[] = JSON.parse(
  readFileSync(
    join(__dirname, "../../../../../contracts/testdata/refusal-reasons.json"),
    "utf8",
  ),
);
const shownRows = table.filter((row) => row.audience.includes("seller"));
const ELSEWHERE = [
  "identity/ACCOUNT_NOT_ACTIVE",
  "identity/HANDOFF_LIMIT",
  "identity/ROLE_NOT_ELIGIBLE",
];
const rows = shownRows.filter(
  (row) =>
    row.domain !== "chat" && !ELSEWHERE.includes(`${row.domain}/${row.reason}`),
);

const refused = (row: RefusalRow) =>
  new ConnectError("raw server text", Code[row.code], undefined, [
    new ErrorInfo({ reason: row.reason, domain: row.domain }),
  ]);

async function payoutText(err: ConnectError) {
  vi.mocked(requestPayout).mockRejectedValue(err);
  const res = await requestPayoutAction(
    "s1",
    {
      amount: 5000,
      bankCode: "VCB",
      accountNumber: "0123456789",
      accountName: "NGUYEN VAN A",
    },
    "key-1",
  );
  return res.ok ? "" : res.error;
}

async function newListingText(err: ConnectError) {
  vi.mocked(createListing).mockRejectedValue(err);
  const form = new FormData();
  for (const [name, value] of Object.entries({
    title: "Phone",
    price: "5000000",
    currency: "VND",
    status: "published",
    stock: "3",
    categoryId: "cat1",
  })) {
    form.set(name, value);
  }
  const res = await saveListingAction({ ok: false, message: "" }, form);
  return res.error ?? "";
}

async function storefrontText(err: ConnectError) {
  vi.mocked(getPrincipal).mockReturnValue({
    id: "s1",
    name: "S",
    scopes: ["listing.write"],
  });
  vi.mocked(setFeaturedListings).mockRejectedValue(err);
  const shop = {
    shopId: "s",
    version: 1,
    name: "S",
    province: 1,
    wardCode: "00008",
    tagline: "",
    theme: "default" as const,
    featured: [],
  };
  const res = await updateShopAction(shop, { ...shop, featured: ["l1"] });
  return res.ok ? "" : res.error;
}

async function replyText(err: ConnectError) {
  vi.mocked(replyToReview).mockRejectedValue(err);
  const res = await replyToReviewAction("l1", "r1", "Cảm ơn");
  return res.ok ? "" : res.error;
}

async function loginText(err: ConnectError) {
  const login = vi.fn().mockRejectedValue(err);
  vi.mocked(makeClients).mockReturnValue({ auth: { login } } as never);
  const form = new FormData();
  form.set("identifier", "shop");
  form.set("password", "pw");
  const res = await loginAction({ ok: false }, form);
  return res.error ?? "";
}

async function bundleText(err: ConnectError) {
  vi.mocked(createBundle).mockRejectedValue(err);
  const res = await createBundleAction("Combo", ["l1", "l2"], 5000);
  return res.ok ? "" : res.error;
}

async function adText(err: ConnectError) {
  vi.mocked(createAdCampaign).mockRejectedValue(err);
  const res = await createAdCampaignAction("l1", 100000, 1000);
  return res.ok ? "" : res.error;
}

async function subscribeText(err: ConnectError) {
  vi.mocked(subscribe).mockRejectedValue(err);
  const res = await subscribeAction("pro");
  return res.ok ? "" : res.error;
}

async function cancelPlanText(err: ConnectError) {
  vi.mocked(cancelSubscription).mockRejectedValue(err);
  const res = await cancelSubscriptionAction();
  return res.ok ? "" : res.error;
}

async function voucherText(err: ConnectError) {
  vi.mocked(createVoucher).mockRejectedValue(err);
  const res = await createShopVoucherAction({} as never);
  return res.ok ? "" : res.error;
}

async function campaignText(err: ConnectError) {
  vi.mocked(promotion).mockReturnValue({
    flashSale: { createCampaign: vi.fn().mockRejectedValue(err) },
  } as never);
  const res = await createCampaignAction({
    listingId: "l1",
    salePrice: 1000,
    stockCap: 1,
    perBuyerLimit: 1,
    startsAt: new Date(),
    endsAt: new Date(),
    idempotencyKey: "key-1",
  });
  return res.ok ? "" : res.error;
}

async function verificationText(err: ConnectError) {
  vi.mocked(submitKyc).mockRejectedValue(err);
  const res = await submitKycAction(KycDocumentType.NATIONAL_ID, ["d1"]);
  return res.ok ? "" : res.error;
}

async function noticeText(err: ConnectError) {
  vi.mocked(markNotificationRead).mockRejectedValue(err);
  const res = await markNotificationReadAction("n1");
  return res.ok ? "" : res.error;
}

type Show = (err: ConnectError) => string | Promise<string>;

const shownBy: Record<string, Show> = {
  "listing/BUNDLE_TITLE_REFUSED": bundleText,
  "listing/BUNDLE_TITLE_LENGTH": bundleText,
  "listing/BUNDLE_SCREEN_UNAVAILABLE": bundleText,
  "listing/BUNDLE_PRICE_OUT_OF_RANGE": bundleText,
  "listing/BUNDLE_LISTING_REPEATED": bundleText,
  "listing/BUNDLE_LISTING_HAS_VARIANTS": bundleText,
  "listing/BUNDLE_LISTING_COUNT": bundleText,
  "promotion.platform/VOUCHER_QUOTA_INVALID": voucherText,
  "promotion.platform/VOUCHER_PER_USER_LIMIT_INVALID": voucherText,
  "promotion.platform/VOUCHER_PERIOD_INVALID": voucherText,
  "promotion.platform/VOUCHER_PERCENT_ABOVE_MAX": voucherText,
  "promotion.platform/VOUCHER_MIN_SPEND_INVALID": voucherText,
  "promotion.platform/VOUCHER_MAX_DISCOUNT_INVALID": voucherText,
  "promotion.platform/VOUCHER_DISCOUNT_VALUE_INVALID": voucherText,
  "promotion.platform/VOUCHER_DISCOUNT_TYPE_REQUIRED": voucherText,
  "promotion.platform/VOUCHER_CODE_TAKEN": voucherText,
  "promotion.platform/VOUCHER_CODE_INVALID": voucherText,
  "promotion.platform/AD_CAMPAIGN_ENDED": adText,
  "promotion.platform/AD_BUDGET_TOO_HIGH": adText,
  "promotion.platform/AD_BUDGET_SPENT": adText,
  "promotion.platform/AD_BUDGET_BELOW_BID": adText,
  "promotion.platform/AD_BID_TOO_LOW": adText,
  "promotion.platform/AD_BID_TOO_HIGH": adText,
  listing: newListingText,
  shop: storefrontText,
  verification: verificationText,
  notification: noticeText,
  "promotion.platform": campaignText,
  "promotion.platform/NO_PAID_PLAN": cancelPlanText,
  "promotion.platform/SUBSCRIPTION_BALANCE_SHORT": subscribeText,
  engagement: replyText,
  "identity/ACCOUNT_LOCKED": loginText,
  order: sellerOrderError,
  payment: payoutText,
  "listing/PLAN_FEATURED_LIMIT": storefrontText,
  "listing/PLAN_LISTING_LIMIT": newListingText,
  "listing/SHOP_REQUIRED": newListingText,
  "listing/SHOP_NOT_SELLING": newListingText,
};

beforeEach(() => vi.clearAllMocks());

describe("refusal reasons the services send to a seller", () => {
  it("come from domains that have a handler, chat apart", () => {
    for (const domain of new Set(rows.map((row) => row.domain))) {
      expect(
        shownBy[domain] ?? shownBy[`${domain}/ACCOUNT_LOCKED`],
      ).toBeDefined();
    }
    for (const reason of ELSEWHERE) {
      expect(shownRows.map((r) => `${r.domain}/${r.reason}`)).toContain(reason);
    }
  });

  it.each(rows)("$domain $reason has its own text", async (row) => {
    const show = shownBy[`${row.domain}/${row.reason}`] ?? shownBy[row.domain];
    const text = await show(refused(row));
    const unknown = await show(
      refused({
        ...row,
        reason: "SOMETHING_NEW",
        code: row.reason === "ACCOUNT_LOCKED" ? "Internal" : row.code,
      }),
    );
    expect(text).not.toBe("");
    expect(text).not.toBe(GENERIC_ERROR_MESSAGE);
    expect(text).not.toBe(unknown);
    expect(text).not.toContain("raw server text");
  });
});
