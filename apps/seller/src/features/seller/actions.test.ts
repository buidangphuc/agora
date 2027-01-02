import { readFileSync } from "node:fs";
import { reasonText } from "@fe-platform/contract/views/refusals";
import { join } from "node:path";

import { proto3 } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import { revalidatePath } from "next/cache";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { GENERIC_ERROR_MESSAGE } from "@/lib/action-result";
import {
  createBundle,
  listMyListings,
  setFeaturedListings,
} from "@/lib/gateway/listings";
import { requestPayout } from "@/lib/gateway/payment";
import {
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
import { updateShop } from "@/lib/gateway/shop-owner";
import { ListingStatus } from "@fe-platform/contract/platform/listing/v1/listing_pb";
import {
  DiscountType,
  VoucherScope,
} from "@fe-platform/contract/platform/promotion/v1/promotion_pb";
import {
  cancelCampaignAction,
  cancelSubscriptionAction,
  createAdCampaignAction,
  createBundleAction,
  createCampaignAction,
  createShopVoucherAction,
  deactivateShopVoucherAction,
  pauseAdCampaignAction,
  requestPayoutAction,
  resumeAdCampaignAction,
  searchMyListingsAction,
  subscribeAction,
  updateShopAction,
} from "./actions";

vi.mock("@/lib/gateway/listings", () => ({
  createBundle: vi.fn(),
  setFeaturedListings: vi.fn(),
  listMyListings: vi.fn(),
}));
vi.mock("@/lib/gateway/shop-owner", () => ({ updateShop: vi.fn() }));
vi.mock("@/lib/gateway/payment", () => ({ requestPayout: vi.fn() }));
vi.mock("@/lib/gateway/promotion", () => ({
  createAdCampaign: vi.fn(),
  pauseAdCampaign: vi.fn(),
  resumeAdCampaign: vi.fn(),
  subscribe: vi.fn(),
  cancelSubscription: vi.fn(),
  createVoucher: vi.fn(),
  createCampaign: vi.fn(),
  cancelMyCampaign: vi.fn(),
  deactivateMyShopVoucher: vi.fn(),
}));
vi.mock("@/lib/gateway/session", () => ({ getPrincipal: vi.fn() }));

const GENERIC = "Có lỗi xảy ra. Vui lòng tải lại trang và thử lại.";

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(getPrincipal).mockReturnValue({
    id: "Seller-ID-123",
    name: "S",
    scopes: ["listing.write"],
  });
});

const PAYOUT = {
  amount: 5000,
  bankCode: "VCB",
  accountNumber: "0123456789",
  accountName: "NGUYEN VAN A",
};

describe("requestPayoutAction", () => {
  it("returns ok and revalidates the wallet", async () => {
    vi.mocked(requestPayout).mockResolvedValue(undefined);
    expect(await requestPayoutAction("s1", PAYOUT, "key-1")).toEqual({
      ok: true,
    });
    expect(requestPayout).toHaveBeenCalledWith("s1", PAYOUT, "key-1");
    expect(revalidatePath).toHaveBeenCalledWith("/seller/wallet");
  });

  it("rejects a non-positive amount without calling the gateway", async () => {
    const res = await requestPayoutAction(
      "s1",
      { ...PAYOUT, amount: 0 },
      "key-1",
    );
    expect(res).toEqual({ ok: false, error: "Số tiền rút phải lớn hơn 0." });
    expect(requestPayout).not.toHaveBeenCalled();
  });

  it.each([
    ["no bank", { bankCode: "" }],
    ["unknown bank", { bankCode: "NOPE" }],
    ["short account number", { accountNumber: "12345" }],
    ["account number with letters", { accountNumber: "12345678a" }],
    ["blank account name", { accountName: "  " }],
    ["long account name", { accountName: "A".repeat(129) }],
  ])(
    "rejects invalid bank details without calling the gateway: %s",
    async (_name, patch) => {
      const res = await requestPayoutAction(
        "s1",
        { ...PAYOUT, ...patch },
        "key-1",
      );
      expect(res).toEqual({ ok: false, error: expect.any(String) });
      expect(requestPayout).not.toHaveBeenCalled();
    },
  );

  it.each([
    ["a plain error", new Error("socket closed")],
    ["a timeout", new ConnectError("late", Code.DeadlineExceeded)],
    ["an internal error", new ConnectError("boom", Code.Internal)],
    ["a rate limit", new ConnectError("slow down", Code.ResourceExhausted)],
  ])("marks %s as unanswered", async (_name, err) => {
    vi.mocked(requestPayout).mockRejectedValue(err);
    expect(await requestPayoutAction("s1", PAYOUT, "key-1")).toEqual({
      ok: false,
      error: "Chưa nhận được kết quả, vui lòng gửi lại.",
      unanswered: true,
    });
    expect(revalidatePath).not.toHaveBeenCalled();
  });

  it.each([
    Code.PermissionDenied,
    Code.Unauthenticated,
    Code.InvalidArgument,
    Code.AlreadyExists,
  ])("treats code %s as a definite refusal", async (code) => {
    vi.mocked(requestPayout).mockRejectedValue(new ConnectError("no", code));
    expect(await requestPayoutAction("s1", PAYOUT, "key-1")).toEqual({
      ok: false,
      error: GENERIC,
    });
  });
});

const ErrorInfo = proto3.makeMessageType("google.rpc.ErrorInfo", [
  { no: 1, name: "reason", kind: "scalar", T: 9 },
  { no: 2, name: "domain", kind: "scalar", T: 9 },
]);

describe("seller-kyc-ui: requestPayoutAction error mapping", () => {
  const refusal = (reason?: string) =>
    new ConnectError(
      "raw server text",
      Code.FailedPrecondition,
      undefined,
      reason ? [new ErrorInfo({ reason, domain: "payment" })] : undefined,
    );

  it.each([
    ["SELLER_VERIFICATION_REQUIRED", "Cần xác minh danh tính để rút tiền."],
    [
      "FUNDS_ON_HOLD",
      "Số tiền này đang được giữ nên chưa thể rút. Xem lý do ở mục Đang giữ.",
    ],
    ["INSUFFICIENT_BALANCE", "Số dư không đủ để rút số tiền này."],
    ["SOMETHING_NEW", "Yêu cầu rút tiền thất bại."],
    [undefined, "Yêu cầu rút tiền thất bại."],
  ])(
    "a payout refused with reason %s shows its own message",
    async (reason, error) => {
      vi.mocked(requestPayout).mockRejectedValue(refusal(reason));
      expect(await requestPayoutAction("s1", PAYOUT, "key-1")).toEqual({
        ok: false,
        error,
      });
      expect(revalidatePath).not.toHaveBeenCalled();
    },
  );

  it("names each refused payout", async () => {
    const rows: {
      domain: string;
      reason: string;
      code: keyof typeof Code;
      audience: string[];
    }[] = JSON.parse(
      readFileSync(
        join(
          __dirname,
          "../../../../../contracts/testdata/refusal-reasons.json",
        ),
        "utf8",
      ),
    );
    const texts: string[] = [];
    for (const row of rows) {
      if (row.domain !== "payment" || !row.audience.includes("seller"))
        continue;
      vi.mocked(requestPayout).mockRejectedValue(
        new ConnectError("raw server text", Code[row.code], undefined, [
          new ErrorInfo({ reason: row.reason, domain: row.domain }),
        ]),
      );
      const res = await requestPayoutAction("s1", PAYOUT, "key-1");
      texts.push(res.ok ? "" : res.error);
      expect(res).not.toHaveProperty("unanswered");
    }
    expect(texts).toContain("Ngân hàng này chưa được hỗ trợ.");
    expect(texts).toContain(
      "Yêu cầu này đã được gửi với số tiền khác. Hãy tải lại trang và kiểm tra lịch sử rút tiền.",
    );
    expect(new Set(texts).size).toBe(texts.length);
    for (const generic of [
      "",
      "Yêu cầu rút tiền thất bại.",
      GENERIC_ERROR_MESSAGE,
    ])
      expect(texts).not.toContain(generic);
  });

  it("Verification outage during payout shows a retry message: UNAVAILABLE", async () => {
    vi.mocked(requestPayout).mockRejectedValue(
      new ConnectError("kyc backend down", Code.Unavailable),
    );
    expect(await requestPayoutAction("s1", PAYOUT, "key-1")).toEqual({
      ok: false,
      error: "Chưa kiểm tra được trạng thái xác minh, vui lòng thử lại sau",
      unanswered: true,
    });
  });

  it("A verified seller sees no notice and can pay out: success unchanged", async () => {
    vi.mocked(requestPayout).mockResolvedValue(undefined);
    expect(await requestPayoutAction("s1", PAYOUT, "key-1")).toEqual({
      ok: true,
    });
  });
});

describe("subscribeAction", () => {
  it("revalidates plans and returns the activated plan on success", async () => {
    const subscription = {
      planId: "p1",
      tier: 2,
      active: true,
      currentPeriodEnd: "2026-12-13T06:00:00.000Z",
      autoRenew: true,
    };
    vi.mocked(subscribe).mockResolvedValue({ ok: true, subscription });
    expect(await subscribeAction("p1")).toEqual({
      ok: true,
      data: { ...subscription, tier: "PRO" },
    });
    expect(revalidatePath).toHaveBeenCalledWith("/seller/plans");
  });

  it("hides the failure message", async () => {
    vi.mocked(subscribe).mockResolvedValue({ ok: false, message: "nope" });
    expect(await subscribeAction("p1")).toEqual({
      ok: false,
      error: "Đăng ký gói thất bại.",
    });
  });
});

describe("createBundleAction", () => {
  it("validates with the error field", async () => {
    expect(await createBundleAction("  ", ["a", "b"], 10)).toEqual({
      ok: false,
      error: "Nhập tên combo.",
    });
    expect(await createBundleAction("x", ["a"], 10)).toEqual({
      ok: false,
      error: "Chọn ít nhất 2 sản phẩm cho combo.",
    });
    expect(await createBundleAction("x", ["a", "b"], 0)).toEqual({
      ok: false,
      error: "Giá combo phải lớn hơn 0.",
    });
    expect(createBundle).not.toHaveBeenCalled();
  });

  it("returns the bundle in data and revalidates", async () => {
    const bundle = { id: "b1", title: "x" };
    vi.mocked(createBundle).mockResolvedValue(bundle as never);
    expect(await createBundleAction("x", ["a", "b"], 10)).toEqual({
      ok: true,
      data: { bundle },
    });
    expect(revalidatePath).toHaveBeenCalledWith("/seller/bundles");
  });
});

describe("createAdCampaignAction", () => {
  it("validates and returns the campaign in data", async () => {
    expect(await createAdCampaignAction("", 1, 1)).toMatchObject({ ok: false });
    expect(await createAdCampaignAction("l", 0, 1)).toMatchObject({
      ok: false,
    });
    const campaign = { id: "c1" };
    vi.mocked(createAdCampaign).mockResolvedValue(campaign as never);
    expect(await createAdCampaignAction("l", 5000, 500)).toEqual({
      ok: true,
      data: { campaign },
    });
    expect(revalidatePath).toHaveBeenCalledWith("/seller/ads");
  });

  it("rejects bid below 500 without calling the service (Bid below minimum is rejected)", async () => {
    const res = await createAdCampaignAction("l", 5000, 499);
    expect(res).toEqual({ ok: false, error: "Giá thầu tối thiểu là 500đ." });
    expect(createAdCampaign).not.toHaveBeenCalled();
  });

  it("accepts a bid of exactly 500 (Bid of exactly 500 is accepted)", async () => {
    const campaign = { id: "c1", bid: 500 };
    vi.mocked(createAdCampaign).mockResolvedValue(campaign as never);
    expect(await createAdCampaignAction("l", 5000, 500)).toEqual({
      ok: true,
      data: { campaign },
    });
    expect(createAdCampaign).toHaveBeenCalledWith("l", 5000, 500);
  });
});

describe("pauseAdCampaignAction", () => {
  it("pauses and returns the refreshed campaign (Pause an active campaign)", async () => {
    const campaign = { id: "c1", status: "PAUSED" };
    vi.mocked(pauseAdCampaign).mockResolvedValue(campaign as never);
    expect(await pauseAdCampaignAction("c1")).toEqual({
      ok: true,
      data: { campaign },
    });
    expect(pauseAdCampaign).toHaveBeenCalledWith("c1");
    expect(revalidatePath).toHaveBeenCalledWith("/seller/ads");
  });

  it("pause maps NOT_FOUND to the not-found message (Another seller's campaign is not found)", async () => {
    vi.mocked(pauseAdCampaign).mockRejectedValue(
      new ConnectError("campaign not found", Code.NotFound),
    );
    expect(await pauseAdCampaignAction("other")).toEqual({
      ok: false,
      error: "Không tìm thấy chiến dịch.",
    });
  });
});

describe("resumeAdCampaignAction", () => {
  it("resumes and returns the refreshed campaign (Resume a paused campaign)", async () => {
    const campaign = { id: "c1", status: "ACTIVE" };
    vi.mocked(resumeAdCampaign).mockResolvedValue(campaign as never);
    expect(await resumeAdCampaignAction("c1")).toEqual({
      ok: true,
      data: { campaign },
    });
    expect(resumeAdCampaign).toHaveBeenCalledWith("c1");
    expect(revalidatePath).toHaveBeenCalledWith("/seller/ads");
  });

  it("resume maps NOT_FOUND to the not-found message (Another seller's campaign is not found)", async () => {
    vi.mocked(resumeAdCampaign).mockRejectedValue(
      new ConnectError("campaign not found", Code.NotFound),
    );
    expect(await resumeAdCampaignAction("other")).toEqual({
      ok: false,
      error: "Không tìm thấy chiến dịch.",
    });
  });

  it("resume maps FAILED_PRECONDITION to the budget message (Budget-exhausted campaign cannot resume)", async () => {
    vi.mocked(resumeAdCampaign).mockRejectedValue(
      new ConnectError("remaining below bid", Code.FailedPrecondition),
    );
    expect(await resumeAdCampaignAction("c1")).toEqual({
      ok: false,
      error: "Ngân sách còn lại thấp hơn giá thầu, không thể tiếp tục chạy.",
    });
  });
});

const base = {
  shopId: "shop-9",
  version: 2,
  name: "Tiệm Hoa",
  province: 1,
  wardCode: "00008",
  tagline: "Hoa tươi",
  theme: "festive" as const,
  featured: ["a", "b", "c"],
};

const save = (over: Record<string, unknown> = {}) =>
  updateShopAction(base, { ...base, ...over } as never);

const sent = () => vi.mocked(updateShop).mock.calls[0]?.[0];

describe("updateShopAction refusals and fields", () => {
  beforeEach(() => {
    vi.mocked(updateShop).mockResolvedValue({ version: 3 } as never);
    vi.mocked(setFeaturedListings).mockImplementation(async (_s, ids) => ids);
  });

  it("Seller shop UI: saving sends the full storefront once - updateShopAction keeps unchanged fields", async () => {
    const res = await save({ tagline: "Mới" });
    expect(res.ok).toBe(true);
    expect(updateShop).toHaveBeenCalledTimes(1);
    expect(sent()).toStrictEqual({
      shopId: "shop-9",
      expectedVersion: 2n,
      tagline: "Mới",
    });
    expect(setFeaturedListings).not.toHaveBeenCalled();
    expect(revalidatePath).toHaveBeenCalledWith("/seller", "layout");
  });

  it("Seller shop UI: a tampered seller id is ignored - seller id comes from the session", async () => {
    await save({ tagline: "Mới", sellerId: "Other-Seller" });
    expect(JSON.stringify(vi.mocked(revalidatePath).mock.calls)).not.toContain(
      "Other-Seller",
    );
    expect(sent()).not.toHaveProperty("sellerId");
  });

  it("Seller shop UI: a principal without listing.write cannot save - storefront save refused without scope", async () => {
    vi.mocked(getPrincipal).mockReturnValue(null);
    expect(await save({ tagline: "x" })).toMatchObject({
      ok: false,
      error: "Bạn cần đăng nhập để cập nhật gian hàng.",
    });
    vi.mocked(getPrincipal).mockReturnValue({
      id: "Seller-ID-123",
      name: "S",
      scopes: ["orders.read"],
    });
    expect(await save({ tagline: "x" })).toMatchObject({
      ok: false,
      error: "Bạn không có quyền cập nhật gian hàng.",
    });
    expect(updateShop).not.toHaveBeenCalled();
    expect(setFeaturedListings).not.toHaveBeenCalled();
  });

  it("Seller shop UI: an empty tagline clears the tagline only - empty tagline keeps other fields", async () => {
    await save({ tagline: "" });
    expect(sent()).toStrictEqual({
      shopId: "shop-9",
      expectedVersion: 2n,
      tagline: "",
    });
  });

  it("Seller shop UI: removing the banner clears it - remove banner sends empty url", async () => {
    await save({ bannerKey: "" });
    expect(sent()).toStrictEqual({
      shopId: "shop-9",
      expectedVersion: 2n,
      bannerKey: "",
    });
  });

  it("Seller shop UI: reordering changes the saved order - featured order is kept", async () => {
    await save({ featured: ["a", "c", "b"] });
    expect(setFeaturedListings).toHaveBeenCalledWith("shop-9", ["a", "c", "b"]);
  });

  it("Seller shop UI: a 120-character tagline is accepted and 121 is refused - action re-validates", async () => {
    expect((await save({ tagline: "a".repeat(120) })).ok).toBe(true);
    vi.mocked(updateShop).mockClear();
    expect(await save({ tagline: "a".repeat(121) })).toMatchObject({
      ok: false,
      error: "Tagline tối đa 120 ký tự.",
    });
    expect(await save({ tagline: "a\nb" })).toMatchObject({
      ok: false,
      error: "Tagline không được chứa ký tự điều khiển.",
    });
    expect(updateShop).not.toHaveBeenCalled();
  });

  it("Seller shop UI: The seventh featured listing is refused - action refuses more than six ids", async () => {
    const six = ["1", "2", "3", "4", "5", "6"];
    expect((await save({ featured: six })).ok).toBe(true);
    vi.mocked(setFeaturedListings).mockClear();
    expect(await save({ featured: [...six, "7"] })).toMatchObject({
      ok: false,
      error: "Tối đa 6 sản phẩm nổi bật.",
    });
    expect(setFeaturedListings).not.toHaveBeenCalled();
  });

  it("Seller shop UI: a theme outside the set is refused", async () => {
    expect((await save({ theme: "warm" })).ok).toBe(false);
    expect(updateShop).not.toHaveBeenCalled();
  });

  it("Seller shop UI: a featured listing of another seller is rejected by the server - error mapping", async () => {
    vi.mocked(setFeaturedListings).mockRejectedValue(
      new ConnectError("not yours", Code.InvalidArgument),
    );
    expect(await save({ featured: ["foreign"] })).toMatchObject({
      ok: false,
      error: `Chưa lưu được sản phẩm nổi bật: ${GENERIC}`,
    });
    expect(revalidatePath).not.toHaveBeenCalled();
  });

  it("names the plan limit on featured listings", async () => {
    const refuse = async (reason: string) => {
      vi.mocked(setFeaturedListings).mockRejectedValue(
        new ConnectError("limit", Code.ResourceExhausted, undefined, [
          new ErrorInfo({ reason, domain: "listing" }),
        ]),
      );
      return save({ featured: ["a"] });
    };
    expect(await refuse("PLAN_FEATURED_LIMIT")).toMatchObject({
      error: `Chưa lưu được sản phẩm nổi bật: ${reasonText("listing/PLAN_FEATURED_LIMIT", "seller")}`,
    });
    expect(await refuse("SOMETHING_NEW")).toMatchObject({
      error: `Chưa lưu được sản phẩm nổi bật: ${GENERIC}`,
    });
  });
});

describe("searchMyListingsAction", () => {
  const page = {
    items: [{ id: "l1", title: "Áo thun" }],
    nextCursor: "next-should-not-be-followed",
    total: 1,
  };

  it("Seller shop UI: search runs on the server with the typed query - PUBLISHED, one page of 20", async () => {
    vi.mocked(listMyListings).mockResolvedValue(page as never);
    const res = await searchMyListingsAction("  áo ");
    expect(listMyListings).toHaveBeenCalledTimes(1);
    expect(listMyListings).toHaveBeenCalledWith({
      statuses: [ListingStatus.PUBLISHED],
      query: "áo",
      pageSize: 20,
    });
    expect(res.ok).toBe(true);
    if (res.ok) expect(JSON.stringify(res.data)).toContain("Áo thun");
  });

  it("Seller shop UI: search runs on the server with the typed query - query is never logged", async () => {
    const spies = (["log", "info", "warn", "error", "debug"] as const).map(
      (m) => vi.spyOn(console, m).mockImplementation(() => {}),
    );
    vi.mocked(listMyListings).mockResolvedValueOnce(page as never);
    await searchMyListingsAction("secret-áo");
    vi.mocked(listMyListings).mockRejectedValueOnce(
      new ConnectError("down", Code.Unavailable),
    );
    await searchMyListingsAction("secret-áo");
    for (const spy of spies) {
      expect(JSON.stringify(spy.mock.calls)).not.toContain("secret-áo");
      spy.mockRestore();
    }
  });

  it("Seller shop UI: a search failure leaves the selection intact - failure becomes an error result", async () => {
    vi.mocked(listMyListings).mockRejectedValue(
      new ConnectError("down", Code.Unavailable),
    );
    expect(await searchMyListingsAction("áo")).toEqual({
      ok: false,
      error: "Không tải được danh sách sản phẩm.",
    });
  });

  it("Seller shop UI: search query over 100 characters is refused before any call", async () => {
    const res = await searchMyListingsAction("a".repeat(101));
    expect(res.ok).toBe(false);
    expect(listMyListings).not.toHaveBeenCalled();
  });

  it("searchMyListingsAction denies a principal without listing.write", async () => {
    vi.mocked(getPrincipal).mockReturnValue({
      id: "buyer",
      name: "B",
      scopes: ["order.read"],
    });
    const res = await searchMyListingsAction("");
    expect(res.ok).toBe(false);
    expect(JSON.stringify(res)).not.toContain("Áo thun");
    expect(listMyListings).not.toHaveBeenCalled();
  });

  it("Search fails: the action returns an error result and no listing", async () => {
    vi.mocked(listMyListings).mockRejectedValue(
      new ConnectError("down", Code.Unavailable),
    );
    const res = await searchMyListingsAction("");
    expect(res.ok).toBe(false);
    expect("data" in res && res.data).toBeFalsy();
  });

  it("Seller shop UI: a principal without listing.write cannot search", async () => {
    vi.mocked(getPrincipal).mockReturnValue(null);
    expect((await searchMyListingsAction("áo")).ok).toBe(false);
    vi.mocked(getPrincipal).mockReturnValue({
      id: "s",
      name: "S",
      scopes: [],
    });
    expect((await searchMyListingsAction("áo")).ok).toBe(false);
    expect(listMyListings).not.toHaveBeenCalled();
  });
});

describe("marketing actions", () => {
  const voucherInput = {
    code: "GIAM10",
    discountType: DiscountType.PERCENT,
    discountValue: 10,
    minSpend: 0,
    maxDiscount: 0,
    quota: 100,
    startsAt: new Date("2026-06-16T00:00:00Z"),
    endsAt: new Date("2026-06-30T00:00:00Z"),
  };
  const campaignInput = {
    listingId: "l1",
    salePrice: 50000,
    stockCap: 10,
    perBuyerLimit: 0,
    startsAt: new Date("2026-06-16T00:00:00Z"),
    endsAt: new Date("2026-06-17T00:00:00Z"),
    idempotencyKey: "key-12345678",
  };

  it("marketing actions answer denied without listing.write", async () => {
    vi.mocked(getPrincipal).mockReturnValue({
      id: "buyer",
      name: "B",
      scopes: [],
    });
    const results = [
      await createShopVoucherAction(voucherInput),
      await deactivateShopVoucherAction("v1"),
      await createCampaignAction(campaignInput),
      await cancelCampaignAction("c1"),
    ];
    for (const r of results) expect(r.ok).toBe(false);
    expect(createVoucher).not.toHaveBeenCalled();
    expect(deactivateMyShopVoucher).not.toHaveBeenCalled();
    expect(createCampaign).not.toHaveBeenCalled();
    expect(cancelMyCampaign).not.toHaveBeenCalled();
    expect(revalidatePath).not.toHaveBeenCalled();
  });

  it("marketing actions answer denied for an anonymous principal", async () => {
    vi.mocked(getPrincipal).mockReturnValue(null as never);
    expect((await deactivateShopVoucherAction("v1")).ok).toBe(false);
    expect(deactivateMyShopVoucher).not.toHaveBeenCalled();
  });

  it("createShopVoucherAction creates a SHOP voucher without a seller id and revalidates the hub", async () => {
    vi.mocked(createVoucher).mockResolvedValue({ id: "v1" } as never);
    const res = await createShopVoucherAction(voucherInput);
    expect(res.ok).toBe(true);
    expect(createVoucher).toHaveBeenCalledTimes(1);
    const arg = vi.mocked(createVoucher).mock.calls[0][0] as unknown as Record<
      string,
      unknown
    >;
    expect(arg.scope).toBe(VoucherScope.SHOP);
    expect(arg.code).toBe("GIAM10");
    expect(arg).not.toHaveProperty("sellerId");
    expect(revalidatePath).toHaveBeenCalledWith("/seller/marketing");
  });

  it("Duplicate code shows the server error: ALREADY_EXISTS answers Mã voucher đã tồn tại", async () => {
    vi.mocked(createVoucher).mockRejectedValue(
      new ConnectError("dup", Code.AlreadyExists),
    );
    expect(await createShopVoucherAction(voucherInput)).toEqual({
      ok: false,
      error: "Mã voucher đã tồn tại",
    });
    expect(revalidatePath).not.toHaveBeenCalled();
  });

  it("createShopVoucherAction hides the server message of any other refusal", async () => {
    vi.mocked(createVoucher).mockRejectedValue(
      new ConnectError("discount_value is invalid", Code.InvalidArgument),
    );
    expect(await createShopVoucherAction(voucherInput)).toEqual({
      ok: false,
      error: GENERIC,
    });
  });

  it("deactivateShopVoucherAction deactivates and revalidates the hub", async () => {
    vi.mocked(deactivateMyShopVoucher).mockResolvedValue({
      ok: true,
      voucher: { id: "v1" },
    } as never);
    expect((await deactivateShopVoucherAction("v1")).ok).toBe(true);
    expect(deactivateMyShopVoucher).toHaveBeenCalledWith("v1");
    expect(revalidatePath).toHaveBeenCalledWith("/seller/marketing");
  });

  it("deactivating an already deactivated voucher is accepted", async () => {
    vi.mocked(deactivateMyShopVoucher).mockResolvedValue({
      ok: true,
      voucher: { id: "v1", active: false },
    } as never);
    expect(await deactivateShopVoucherAction("v1")).toEqual({ ok: true });
    expect(revalidatePath).toHaveBeenCalledWith("/seller/marketing");
  });

  it("Another seller's voucher id is denied: message shown and nothing revalidated", async () => {
    vi.mocked(deactivateMyShopVoucher).mockResolvedValue({
      ok: false,
      code: "denied",
      message: "perm",
    } as never);
    expect(await deactivateShopVoucherAction("v-foreign")).toEqual({
      ok: false,
      error: "Không có quyền hoặc voucher không tồn tại",
    });
    expect(revalidatePath).not.toHaveBeenCalled();
  });

  it("createCampaignAction forwards the input and revalidates the hub", async () => {
    vi.mocked(createCampaign).mockResolvedValue({
      ok: true,
      campaign: { id: "c1" },
    } as never);
    const res = await createCampaignAction(campaignInput);
    expect(res.ok).toBe(true);
    expect(createCampaign).toHaveBeenCalledWith(campaignInput);
    expect(revalidatePath).toHaveBeenCalledWith("/seller/marketing");
  });

  it("createCampaignAction maps PERMISSION_DENIED for a foreign listing", async () => {
    vi.mocked(createCampaign).mockResolvedValue({
      ok: false,
      code: "denied",
      message: "perm",
    } as never);
    const res = await createCampaignAction(campaignInput);
    expect(res.ok).toBe(false);
    if (!res.ok) expect(res.error.length).toBeGreaterThan(0);
    expect(revalidatePath).not.toHaveBeenCalled();
  });

  it("createCampaignAction hides the server message for a rejected price", async () => {
    vi.mocked(createCampaign).mockResolvedValue({
      ok: false,
      code: "invalid",
      message: "sale price must be below listing price",
    } as never);
    expect(await createCampaignAction(campaignInput)).toEqual({
      ok: false,
      error: GENERIC,
    });
  });

  it("cancelCampaignAction cancels and revalidates the hub", async () => {
    vi.mocked(cancelMyCampaign).mockResolvedValue({
      ok: true,
      campaign: { id: "c1" },
    } as never);
    expect((await cancelCampaignAction("c1")).ok).toBe(true);
    expect(cancelMyCampaign).toHaveBeenCalledWith("c1");
    expect(revalidatePath).toHaveBeenCalledWith("/seller/marketing");
  });

  it("Cancelling a campaign that started meanwhile is refused: shows the words of the refusal and still revalidates", async () => {
    const words = reasonText(
      "promotion.platform/CAMPAIGN_NOT_SCHEDULED",
      "seller",
    );
    vi.mocked(cancelMyCampaign).mockResolvedValue({
      ok: false,
      code: "failed_precondition",
      message: "campaign is not scheduled",
      words,
    } as never);
    expect(await cancelCampaignAction("c1")).toEqual({
      ok: false,
      error: words,
    });
    expect(revalidatePath).toHaveBeenCalledWith("/seller/marketing");
  });

  it("Another seller's campaign id is denied: message shown and nothing revalidated", async () => {
    vi.mocked(cancelMyCampaign).mockResolvedValue({
      ok: false,
      code: "denied",
      message: "perm",
    } as never);
    expect(await cancelCampaignAction("c-foreign")).toEqual({
      ok: false,
      error: "Không có quyền hoặc flash sale không tồn tại",
    });
    expect(revalidatePath).not.toHaveBeenCalled();
  });
});

describe("subscribeAction gateway refusals", () => {
  it("Insufficient balance is explained and nothing changes: FAILED_PRECONDITION", async () => {
    vi.mocked(subscribe).mockRejectedValue(
      new ConnectError("balance", Code.FailedPrecondition),
    );
    expect(await subscribeAction("p-pro")).toEqual({
      ok: false,
      error: "Số dư ví không đủ để trả gói này.",
    });
    expect(revalidatePath).not.toHaveBeenCalled();
  });

  it("Subscribe denied by the gateway shows an error and no change", async () => {
    for (const code of [Code.PermissionDenied, Code.Unauthenticated]) {
      vi.mocked(subscribe).mockRejectedValue(new ConnectError("x", code));
      expect(await subscribeAction("p-pro")).toEqual({
        ok: false,
        error: "Đăng ký gói thất bại.",
      });
    }
    expect(revalidatePath).not.toHaveBeenCalled();
  });
});

describe("cancelSubscriptionAction", () => {
  it("Confirmed cancel calls CancelSubscription once", async () => {
    vi.mocked(cancelSubscription).mockResolvedValue({} as never);
    expect(await cancelSubscriptionAction()).toEqual({ ok: true });
    expect(cancelSubscription).toHaveBeenCalledTimes(1);
    expect(cancelSubscription).toHaveBeenCalledWith();
    expect(revalidatePath).toHaveBeenCalledWith("/seller/plans");
  });

  it("Cancel denied by the gateway shows an error", async () => {
    for (const code of [
      Code.PermissionDenied,
      Code.NotFound,
      Code.Unavailable,
    ]) {
      vi.mocked(cancelSubscription).mockRejectedValue(
        new ConnectError("x", code),
      );
      expect(await cancelSubscriptionAction()).toEqual({
        ok: false,
        error: "Hủy gia hạn thất bại.",
      });
    }
    expect(revalidatePath).not.toHaveBeenCalled();
  });
});
