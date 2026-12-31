import { readFileSync } from "node:fs";
import { join } from "node:path";

import { Code, ConnectError } from "@connectrpc/connect";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { loginAction } from "@/features/auth/actions";
import { saveListingAction } from "@/features/listing/actions";
import { replyToReviewAction } from "@/features/reviews/actions";
import {
  requestPayoutAction,
  updateShopAction,
} from "@/features/seller/actions";
import { GENERIC_ERROR_MESSAGE } from "@/lib/action-result";
import { makeClients } from "@/lib/gateway/client";
import { createListing, setFeaturedListings } from "@/lib/gateway/listings";
import { requestPayout } from "@/lib/gateway/payment";
import { replyToReview } from "@/lib/gateway/reviews";
import { getPrincipal } from "@/lib/gateway/session";
import { ErrorInfo } from "@fe-platform/contract/errors";

import { sellerOrderError } from "./refusals";

vi.mock("next/headers", () => ({
  cookies: vi.fn(),
  headers: () => new Headers(),
}));
vi.mock("@/lib/gateway/client", () => ({ makeClients: vi.fn() }));
vi.mock("@/lib/gateway/ai", () => ({ magicListing: vi.fn() }));
vi.mock("@/lib/gateway/listings", () => ({
  createListing: vi.fn(),
  setFeaturedListings: vi.fn(),
}));
vi.mock("@/lib/gateway/shop-owner", () => ({ updateShop: vi.fn() }));
vi.mock("@/lib/gateway/orders", () => ({
  decideReturn: vi.fn(),
  reportCashPaid: vi.fn(),
}));
vi.mock("@/lib/gateway/payment", () => ({ requestPayout: vi.fn() }));
vi.mock("@/lib/gateway/promotion", () => ({ createCampaign: vi.fn() }));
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
const rows = table.filter((row) => row.audience.includes("seller"));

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

type Show = (err: ConnectError) => string | Promise<string>;

const shownBy: Record<string, Show> = {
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
  it("cover engagement, identity, order, payment and listing", () => {
    expect(new Set(rows.map((row) => row.domain))).toEqual(
      new Set(["engagement", "identity", "order", "payment", "listing"]),
    );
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
