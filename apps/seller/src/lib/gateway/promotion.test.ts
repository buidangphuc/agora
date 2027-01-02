import { Timestamp } from "@bufbuild/protobuf";
import { Code, ConnectError, createPromiseClient } from "@connectrpc/connect";
import { labelOf } from "@fe-platform/contract/views/labels";
import { voucherStateText } from "@fe-platform/contract/views/vouchers";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { formatPeriodEnd } from "@/features/seller/domain/periodEnd";
import {
  AdCampaignStatus,
  CampaignStatus,
  DiscountType,
  PlanTier,
  SubscriptionStatus,
  VoucherScope,
} from "@fe-platform/contract/platform/promotion/v1/promotion_pb";

import {
  cancelMyCampaign,
  cancelSubscription,
  createCampaign,
  deactivateMyShopVoucher,
  getMySubscription,
  listMyAdCampaigns,
  listMyCampaigns,
  listMyShopVouchers,
  listPlans,
  pauseAdCampaign,
  resumeAdCampaign,
  subscribe,
} from "./promotion.js";

vi.mock("@connectrpc/connect", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@connectrpc/connect")>()),
  createPromiseClient: vi.fn(),
}));
vi.mock("./session.js", () => ({
  getToken: vi.fn(() => "test-token"),
  getPrincipal: vi.fn(() => ({ id: "seller-a", name: "A", scopes: [] })),
  SESSION_COOKIE: "session",
}));

const subscriptionRpc = {
  listPlans: vi.fn(),
  subscribe: vi.fn(),
  getEntitlements: vi.fn(),
  getMySubscription: vi.fn(),
  cancelSubscription: vi.fn(),
};
const sponsoredRpc = {
  listMyAdCampaigns: vi.fn(),
  pauseAdCampaign: vi.fn(),
  resumeAdCampaign: vi.fn(),
};
const voucherRpc = {
  listMyShopVouchers: vi.fn(),
  deactivateMyShopVoucher: vi.fn(),
};
const flashRpc = {
  listMyCampaigns: vi.fn(),
  createCampaign: vi.fn(),
  cancelMyCampaign: vi.fn(),
};

beforeEach(() => {
  vi.resetAllMocks();
  vi.mocked(createPromiseClient).mockImplementation(((svc: {
    typeName: string;
  }) =>
    svc.typeName.endsWith("SubscriptionService")
      ? subscriptionRpc
      : svc.typeName.endsWith("SponsoredService")
        ? sponsoredRpc
        : svc.typeName.endsWith("VoucherService")
          ? voucherRpc
          : svc.typeName.endsWith("FlashSaleService")
            ? flashRpc
            : {}) as never);
});

const periodEnd = Timestamp.fromDate(new Date("2026-12-13T06:00:00Z"));

function protoSub(over: Record<string, unknown> = {}) {
  return {
    id: "sub1",
    sellerId: "s1",
    planId: "p-pro",
    tier: PlanTier.PRO,
    status: SubscriptionStatus.ACTIVE,
    currentPeriodEnd: periodEnd,
    autoRenew: true,
    ...over,
  };
}

describe("getMySubscription", () => {
  it("shows a single-digit day and month as dd/MM/yyyy", async () => {
    subscriptionRpc.getMySubscription.mockResolvedValue({
      subscription: {
        ...protoSub(),
        currentPeriodEnd: Timestamp.fromDate(new Date("2027-01-05T03:00:00Z")),
      },
    });
    const sub = await getMySubscription();
    expect(formatPeriodEnd(sub.currentPeriodEnd)).toBe("05/01/2027");
  });

  it("Active PRO seller sees period end and renewal state", async () => {
    subscriptionRpc.getMySubscription.mockResolvedValue({
      subscription: protoSub(),
    });
    const sub = await getMySubscription();
    expect(subscriptionRpc.getMySubscription).toHaveBeenCalledTimes(1);
    expect(sub.tier).toBe(PlanTier.PRO);
    expect(sub.planId).toBe("p-pro");
    expect(formatPeriodEnd(sub.currentPeriodEnd)).toBe("13/12/2026");
    expect(sub.autoRenew).toBe(true);
  });

  it("Active PRO seller sees period end and renewal state: auto_renew off is reported as off", async () => {
    subscriptionRpc.getMySubscription.mockResolvedValue({
      subscription: protoSub({ autoRenew: false }),
    });
    const sub = await getMySubscription();
    expect(sub.tier).toBe(PlanTier.PRO);
    expect(sub.autoRenew).toBe(false);
  });

  it("FREE seller has no period: a missing subscription is FREE", async () => {
    subscriptionRpc.getMySubscription.mockResolvedValue({});
    const sub = await getMySubscription();
    expect(sub.tier).toBe(PlanTier.FREE);
    expect(sub.currentPeriodEnd).toBeFalsy();
    expect(sub.autoRenew).toBe(false);
  });

  it("Subscription read failure disables the buttons: the error is not swallowed into FREE", async () => {
    subscriptionRpc.getMySubscription.mockRejectedValue(
      new ConnectError("down", Code.Unavailable),
    );
    await expect(getMySubscription()).rejects.toBeInstanceOf(ConnectError);
  });
});

describe("subscribe", () => {
  it("returns the plan the server activated, not the requested one", async () => {
    subscriptionRpc.subscribe.mockResolvedValue({ subscription: protoSub() });
    expect(await subscribe("p-prem")).toEqual({
      ok: true,
      subscription: {
        planId: "p-pro",
        tier: PlanTier.PRO,
        active: true,
        currentPeriodEnd: "2026-12-13T06:00:00.000Z",
        autoRenew: true,
      },
    });
    expect(subscriptionRpc.subscribe).toHaveBeenCalledWith({
      planId: "p-prem",
    });
  });
});

describe("subscription state", () => {
  it.each([
    [SubscriptionStatus.ACTIVE, true],
    [SubscriptionStatus.EXPIRED, false],
    [SubscriptionStatus.CANCELLED, false],
  ])("status %s maps to active %s", async (status, active) => {
    subscriptionRpc.subscribe.mockResolvedValue({
      subscription: protoSub({ status }),
    });
    expect(await subscribe("p-free")).toMatchObject({
      ok: true,
      subscription: { planId: "p-pro", active },
    });
  });
});

describe("cancelSubscription", () => {
  it("Confirmed cancel calls CancelSubscription once with an empty request", async () => {
    subscriptionRpc.cancelSubscription.mockResolvedValue({
      subscription: protoSub({ autoRenew: false }),
    });
    const sub = await cancelSubscription();
    expect(subscriptionRpc.cancelSubscription).toHaveBeenCalledTimes(1);
    expect(subscriptionRpc.cancelSubscription).toHaveBeenCalledWith({});
    expect(sub.autoRenew).toBe(false);
    expect(formatPeriodEnd(sub.currentPeriodEnd)).toBe("13/12/2026");
  });

  it("Cancel denied by the gateway rejects with the gateway error", async () => {
    subscriptionRpc.cancelSubscription.mockRejectedValue(
      new ConnectError("no", Code.PermissionDenied),
    );
    await expect(cancelSubscription()).rejects.toMatchObject({
      code: Code.PermissionDenied,
    });
  });
});

describe("listPlans", () => {
  it("Paid plan prices show as whole VND per term: termDays is mapped", async () => {
    subscriptionRpc.listPlans.mockResolvedValue({
      plans: [
        {
          id: "p-pro",
          name: PlanTier.PRO,
          price: 199000n,
          limits: { maxListings: { unlimited: false, count: 100n } },
          termDays: 30,
        },
      ],
    });
    const plans = await listPlans();
    expect(plans[0]).toMatchObject({
      price: 199000,
      termDays: 30,
      features: ["Đăng tối đa 100 tin"],
    });
  });
});

const created = Timestamp.fromDate(new Date("2026-11-10T06:00:00Z"));

function protoCampaign(over: Record<string, unknown> = {}) {
  return {
    id: "c1",
    sellerId: "s1",
    listingId: "l1",
    budget: 50000n,
    bid: 1000n,
    status: AdCampaignStatus.ACTIVE,
    createdAt: created,
    spent: 0n,
    impressions: 0n,
    clicks: 0n,
    unbilledClicks: 0n,
    ...over,
  };
}

describe("ad campaign status words", () => {
  const text = (status: AdCampaignStatus) =>
    labelOf("adCampaignStatus", AdCampaignStatus[status]);

  it("Budget-exhausted campaign cannot resume: PAUSED_BUDGET reads Hết ngân sách", () => {
    expect(text(AdCampaignStatus.PAUSED_BUDGET)).toBe("Hết ngân sách");
  });

  it("Campaigns persist after reload: existing statuses keep their labels", () => {
    expect(text(AdCampaignStatus.ACTIVE)).toBe("Đang chạy");
    expect(text(AdCampaignStatus.PAUSED)).toBe("Tạm dừng");
    expect(text(AdCampaignStatus.ENDED)).toBe("Đã kết thúc");
  });
});

describe("listMyAdCampaigns", () => {
  it("Campaigns persist after reload: maps a fresh campaign with zero counters", async () => {
    sponsoredRpc.listMyAdCampaigns.mockResolvedValue({
      campaigns: [protoCampaign()],
    });
    const res = await listMyAdCampaigns();
    expect(res.ok).toBe(true);
    if (!res.ok) return;
    expect(res.campaigns).toHaveLength(1);
    expect(res.campaigns[0]).toMatchObject({
      id: "c1",
      listingId: "l1",
      budget: 50000,
      bid: 1000,
      spent: 0,
      impressions: 0,
      clicks: 0,
      unbilledClicks: 0,
      status: AdCampaignStatus.ACTIVE,
    });
  });

  it("Spend and counters come from the service: spent, impressions and clicks are mapped", async () => {
    sponsoredRpc.listMyAdCampaigns.mockResolvedValue({
      campaigns: [protoCampaign({ spent: 1000n, impressions: 3n, clicks: 1n })],
    });
    const res = await listMyAdCampaigns();
    if (!res.ok) throw new Error("expected ok");
    expect(res.campaigns[0]).toMatchObject({
      spent: 1000,
      impressions: 3,
      clicks: 1,
      unbilledClicks: 0,
    });
  });

  it("Spend and counters come from the service: int64 at the safe-integer limit is exact", async () => {
    const max = BigInt(Number.MAX_SAFE_INTEGER);
    sponsoredRpc.listMyAdCampaigns.mockResolvedValue({
      campaigns: [protoCampaign({ budget: max, spent: max - 1n, clicks: max })],
    });
    const res = await listMyAdCampaigns();
    if (!res.ok) throw new Error("expected ok");
    expect(res.campaigns[0].budget).toBe(Number.MAX_SAFE_INTEGER);
    expect(res.campaigns[0].spent).toBe(Number.MAX_SAFE_INTEGER - 1);
    expect(res.campaigns[0].clicks).toBe(Number.MAX_SAFE_INTEGER);
  });

  it("Campaigns persist after reload: PAUSED_BUDGET row carries the budget text", async () => {
    sponsoredRpc.listMyAdCampaigns.mockResolvedValue({
      campaigns: [
        protoCampaign({
          status: AdCampaignStatus.PAUSED_BUDGET,
          budget: 5000n,
          bid: 500n,
          spent: 4600n,
        }),
      ],
    });
    const res = await listMyAdCampaigns();
    if (!res.ok) throw new Error("expected ok");
    expect(res.campaigns[0].status).toBe(AdCampaignStatus.PAUSED_BUDGET);
    expect(res.campaigns[0].spent).toBe(4600);
  });

  it("Seller with no campaign sees an empty state: empty list is ok, not an error", async () => {
    sponsoredRpc.listMyAdCampaigns.mockResolvedValue({ campaigns: [] });
    const res = await listMyAdCampaigns();
    expect(res.ok).toBe(true);
    if (res.ok) expect(res.campaigns).toEqual([]);
  });

  it("List failure degrades only the list: UNAVAILABLE resolves to ok false instead of throwing", async () => {
    sponsoredRpc.listMyAdCampaigns.mockRejectedValue(
      new ConnectError("down", Code.Unavailable),
    );
    await expect(listMyAdCampaigns()).resolves.toMatchObject({ ok: false });
  });

  it("List failure degrades only the list: a deadline error resolves to ok false", async () => {
    sponsoredRpc.listMyAdCampaigns.mockRejectedValue(
      new ConnectError("deadline", Code.DeadlineExceeded),
    );
    await expect(listMyAdCampaigns()).resolves.toMatchObject({ ok: false });
  });

  it("List failure degrades only the list: the call is bounded by a 2 s timeout", async () => {
    sponsoredRpc.listMyAdCampaigns.mockResolvedValue({ campaigns: [] });
    await listMyAdCampaigns();
    expect(sponsoredRpc.listMyAdCampaigns).toHaveBeenCalledTimes(1);
    expect(sponsoredRpc.listMyAdCampaigns.mock.calls[0][1]).toEqual({
      timeoutMs: 2000,
    });
  });
});

describe("pauseAdCampaign and resumeAdCampaign", () => {
  it("Pause an active campaign: forwards the id with a 2 s timeout and maps the returned campaign", async () => {
    sponsoredRpc.pauseAdCampaign.mockResolvedValue({
      campaign: protoCampaign({
        status: AdCampaignStatus.PAUSED,
        spent: 2000n,
      }),
    });
    const view = await pauseAdCampaign("c1");
    expect(sponsoredRpc.pauseAdCampaign).toHaveBeenCalledWith(
      { campaignId: "c1" },
      { timeoutMs: 2000 },
    );
    expect(view.status).toBe(AdCampaignStatus.PAUSED);
    expect(view.spent).toBe(2000);
  });

  it("Resume a paused campaign: forwards the id with a 2 s timeout and maps the returned campaign", async () => {
    sponsoredRpc.resumeAdCampaign.mockResolvedValue({
      campaign: protoCampaign({ status: AdCampaignStatus.ACTIVE }),
    });
    const view = await resumeAdCampaign("c1");
    expect(sponsoredRpc.resumeAdCampaign).toHaveBeenCalledWith(
      { campaignId: "c1" },
      { timeoutMs: 2000 },
    );
    expect(view.status).toBe(AdCampaignStatus.ACTIVE);
  });

  it("Another seller's campaign is not found: NOT_FOUND propagates as a ConnectError", async () => {
    sponsoredRpc.pauseAdCampaign.mockRejectedValue(
      new ConnectError("nope", Code.NotFound),
    );
    await expect(pauseAdCampaign("other")).rejects.toMatchObject({
      code: Code.NotFound,
    });
  });

  it("Budget-exhausted campaign cannot resume: FAILED_PRECONDITION propagates as a ConnectError", async () => {
    sponsoredRpc.resumeAdCampaign.mockRejectedValue(
      new ConnectError("budget", Code.FailedPrecondition),
    );
    await expect(resumeAdCampaign("c1")).rejects.toMatchObject({
      code: Code.FailedPrecondition,
    });
  });

  it("Pause an active campaign: a response without a campaign is an error", async () => {
    sponsoredRpc.pauseAdCampaign.mockResolvedValue({});
    await expect(pauseAdCampaign("c1")).rejects.toThrow();
  });

  it("Resume a paused campaign: a response without a campaign is an error", async () => {
    sponsoredRpc.resumeAdCampaign.mockResolvedValue({});
    await expect(resumeAdCampaign("c1")).rejects.toThrow();
  });
});

const NOW = new Date("2026-06-15T12:00:00Z");
const ts = (d: Date) => Timestamp.fromDate(d);
const at = (offsetMs: number) => new Date(NOW.getTime() + offsetMs);
const DAY = 86_400_000;

function voucher(over: Record<string, unknown> = {}) {
  return {
    id: "v1",
    code: "GIAM10",
    scope: VoucherScope.SHOP,
    sellerId: "seller-a",
    discountType: DiscountType.PERCENT,
    discountValue: 10n,
    minSpend: 0n,
    maxDiscount: 0n,
    quota: 100n,
    used: 7n,
    startsAt: ts(at(-DAY)),
    endsAt: ts(at(DAY)),
    active: true,
    ...over,
  };
}

function campaign(over: Record<string, unknown> = {}) {
  return {
    id: "c1",
    listingId: "l1",
    variantId: "",
    salePrice: 50000n,
    stockCap: 10n,
    stockSold: 0n,
    startsAt: ts(at(DAY)),
    endsAt: ts(at(2 * DAY)),
    status: CampaignStatus.SCHEDULED,
    sellerId: "seller-a",
    ...over,
  };
}

describe("listMyShopVouchers", () => {
  it("Vouchers of every state are listed with used and quota: labels active/scheduled/ended/deactivated", async () => {
    voucherRpc.listMyShopVouchers.mockResolvedValue({
      vouchers: [
        voucher({ id: "a", code: "A", used: 3n, quota: 50n }),
        voucher({
          id: "b",
          code: "B",
          startsAt: ts(at(DAY)),
          endsAt: ts(at(2 * DAY)),
        }),
        voucher({
          id: "c",
          code: "C",
          startsAt: ts(at(-3 * DAY)),
          endsAt: ts(at(-DAY)),
        }),
        voucher({ id: "d", code: "D", active: false }),
      ],
      page: { nextCursor: "nx", total: 4n },
    });
    const res = await listMyShopVouchers({}, NOW);
    expect(res.ok).toBe(true);
    if (!res.ok) return;
    expect(res.items.map((r) => voucherStateText(r.state))).toEqual([
      "Đang chạy",
      "Chưa bắt đầu",
      "Đã kết thúc",
      "Đã ngừng",
    ]);
    expect(res.items[0]).toMatchObject({
      id: "a",
      code: "A",
      used: 3,
      quota: 50,
    });
    expect(res.nextCursor).toBe("nx");
  });

  it("voucher and campaign rows carry ISO window dates that the hub can format", async () => {
    voucherRpc.listMyShopVouchers.mockResolvedValue({
      vouchers: [voucher()],
      page: { nextCursor: "", total: 1n },
    });
    flashRpc.listMyCampaigns.mockResolvedValue({
      campaigns: [campaign()],
      page: { nextCursor: "", total: 1n },
    });
    const vouchers = await listMyShopVouchers({}, NOW);
    const campaigns = await listMyCampaigns({});
    if (!vouchers.ok || !campaigns.ok) throw new Error("expected ok");
    expect(vouchers.items[0].startsAt).toBe(at(-DAY).toISOString());
    expect(vouchers.items[0].endsAt).toBe(at(DAY).toISOString());
    expect(campaigns.items[0].startsAt).toBe(at(DAY).toISOString());
    expect(campaigns.items[0].endsAt).toBe(at(2 * DAY).toISOString());
  });

  it("Other sellers' vouchers are never shown: only the caller-scoped RPC with paging and no seller id", async () => {
    voucherRpc.listMyShopVouchers.mockResolvedValue({
      vouchers: [],
      page: { nextCursor: "", total: 0n },
    });
    await listMyShopVouchers({ cursor: "cur", pageSize: 20 }, NOW);
    expect(voucherRpc.listMyShopVouchers).toHaveBeenCalledTimes(1);
    expect(voucherRpc.listMyShopVouchers).toHaveBeenCalledWith({
      page: { cursor: "cur", pageSize: 20 },
    });
  });

  it("Vouchers of every state are listed with used and quota: defaults to cursor empty and page size 20", async () => {
    voucherRpc.listMyShopVouchers.mockResolvedValue({ vouchers: [] });
    const res = await listMyShopVouchers({}, NOW);
    expect(voucherRpc.listMyShopVouchers).toHaveBeenCalledWith({
      page: { cursor: "", pageSize: 20 },
    });
    expect(res).toMatchObject({ ok: true, items: [], nextCursor: "" });
  });

  it("a voucher with no use left reads as in admin", async () => {
    voucherRpc.listMyShopVouchers.mockResolvedValue({
      vouchers: [voucher({ used: 50n, quota: 50n })],
    });
    const res = await listMyShopVouchers({}, NOW);
    if (!res.ok) throw new Error("expected ok");
    expect(voucherStateText(res.items[0].state)).toBe("Hết lượt");
  });

  it("voucher state at now == starts_at is active", async () => {
    voucherRpc.listMyShopVouchers.mockResolvedValue({
      vouchers: [voucher({ startsAt: ts(NOW), endsAt: ts(at(DAY)) })],
    });
    const res = await listMyShopVouchers({}, NOW);
    if (!res.ok) throw new Error("expected ok");
    expect(voucherStateText(res.items[0].state)).toBe("Đang chạy");
  });

  it("voucher state at now == ends_at is ended", async () => {
    voucherRpc.listMyShopVouchers.mockResolvedValue({
      vouchers: [voucher({ startsAt: ts(at(-DAY)), endsAt: ts(NOW) })],
    });
    const res = await listMyShopVouchers({}, NOW);
    if (!res.ok) throw new Error("expected ok");
    expect(voucherStateText(res.items[0].state)).toBe("Đã kết thúc");
  });

  it("voucher state one second outside the window is scheduled / ended", async () => {
    voucherRpc.listMyShopVouchers.mockResolvedValue({
      vouchers: [
        voucher({ startsAt: ts(at(1000)), endsAt: ts(at(DAY)) }),
        voucher({ startsAt: ts(at(-DAY)), endsAt: ts(at(-1000)) }),
      ],
    });
    const res = await listMyShopVouchers({}, NOW);
    if (!res.ok) throw new Error("expected ok");
    expect(res.items.map((r) => voucherStateText(r.state))).toEqual([
      "Chưa bắt đầu",
      "Đã kết thúc",
    ]);
  });

  it("voucher state deactivated takes precedence over the time-based states", async () => {
    voucherRpc.listMyShopVouchers.mockResolvedValue({
      vouchers: [
        voucher({
          active: false,
          startsAt: ts(at(DAY)),
          endsAt: ts(at(2 * DAY)),
        }),
        voucher({
          active: false,
          startsAt: ts(at(-2 * DAY)),
          endsAt: ts(at(-DAY)),
        }),
      ],
    });
    const res = await listMyShopVouchers({}, NOW);
    if (!res.ok) throw new Error("expected ok");
    expect(res.items.map((r) => voucherStateText(r.state))).toEqual([
      "Đã ngừng",
      "Đã ngừng",
    ]);
  });

  it.each([
    [Code.PermissionDenied, "denied"],
    [Code.InvalidArgument, "invalid"],
    [Code.Unavailable, "unavailable"],
  ])(
    "Vouchers of every state are listed with used and quota: ConnectError %s becomes typed result %s",
    async (code, typed) => {
      voucherRpc.listMyShopVouchers.mockRejectedValue(
        new ConnectError("boom", code),
      );
      const res = await listMyShopVouchers({ cursor: "bad" }, NOW);
      expect(res).toMatchObject({ ok: false, code: typed });
    },
  );
});

describe("deactivateMyShopVoucher", () => {
  it("Another seller's voucher id is denied: request carries only the voucher id, PERMISSION_DENIED becomes denied", async () => {
    voucherRpc.deactivateMyShopVoucher.mockRejectedValue(
      new ConnectError("nope", Code.PermissionDenied),
    );
    const res = await deactivateMyShopVoucher("v-foreign");
    expect(voucherRpc.deactivateMyShopVoucher).toHaveBeenCalledWith({
      voucherId: "v-foreign",
    });
    expect(res).toMatchObject({ ok: false, code: "denied" });
  });

  it("Deactivating twice is accepted: an already deactivated voucher returns ok", async () => {
    voucherRpc.deactivateMyShopVoucher.mockResolvedValue({
      voucher: voucher({ active: false }),
    });
    const res = await deactivateMyShopVoucher("v1");
    expect(res.ok).toBe(true);
  });

  it("Another seller's voucher id is denied: NOT_FOUND and UNAVAILABLE map to typed results", async () => {
    voucherRpc.deactivateMyShopVoucher.mockRejectedValueOnce(
      new ConnectError("x", Code.NotFound),
    );
    expect(await deactivateMyShopVoucher("v")).toMatchObject({
      ok: false,
      code: "not_found",
    });
    voucherRpc.deactivateMyShopVoucher.mockRejectedValueOnce(
      new ConnectError("x", Code.Unavailable),
    );
    expect(await deactivateMyShopVoucher("v")).toMatchObject({
      ok: false,
      code: "unavailable",
    });
  });
});

describe("listMyCampaigns", () => {
  it("maps campaign status and sold over cap", async () => {
    flashRpc.listMyCampaigns.mockResolvedValue({
      campaigns: [
        campaign({ id: "s", stockCap: 10n, stockSold: 0n }),
        campaign({
          id: "a",
          stockCap: 20n,
          stockSold: 5n,
          status: CampaignStatus.ACTIVE,
        }),
        campaign({ id: "e", status: CampaignStatus.ENDED }),
        campaign({ id: "x", status: CampaignStatus.CANCELLED }),
      ],
      page: { nextCursor: "", total: 4n },
    });
    const res = await listMyCampaigns({});
    if (!res.ok) throw new Error("expected ok");
    expect(
      res.items.map((r) => [
        r.id,
        labelOf("campaignStatus", CampaignStatus[r.status]),
        r.soldText,
      ]),
    ).toEqual([
      ["s", "Sắp chạy", "0/10"],
      ["a", "Đang chạy", "5/20"],
      ["e", "Đã kết thúc", "0/10"],
      ["x", "Đã hủy", "0/10"],
    ]);
    expect(res.items[0]).toMatchObject({ listingId: "l1", salePrice: 50000 });
  });

  it("Other sellers' campaigns are never shown: request has statuses and paging only, no seller id", async () => {
    flashRpc.listMyCampaigns.mockResolvedValue({ campaigns: [] });
    await listMyCampaigns({
      statuses: [CampaignStatus.CANCELLED],
      cursor: "c2",
      pageSize: 20,
    });
    expect(flashRpc.listMyCampaigns).toHaveBeenCalledTimes(1);
    expect(flashRpc.listMyCampaigns).toHaveBeenCalledWith({
      statuses: [CampaignStatus.CANCELLED],
      page: { cursor: "c2", pageSize: 20 },
    });
  });

  it("Campaigns are listed with status and sold over cap: defaults to no status filter, page size 20", async () => {
    flashRpc.listMyCampaigns.mockResolvedValue({ campaigns: [] });
    await listMyCampaigns({});
    expect(flashRpc.listMyCampaigns).toHaveBeenCalledWith({
      statuses: [],
      page: { cursor: "", pageSize: 20 },
    });
  });

  it("Campaigns are listed with status and sold over cap: UNAVAILABLE becomes a typed result", async () => {
    flashRpc.listMyCampaigns.mockRejectedValue(
      new ConnectError("down", Code.Unavailable),
    );
    expect(await listMyCampaigns({})).toMatchObject({
      ok: false,
      code: "unavailable",
    });
  });
});

describe("createCampaign", () => {
  const input = {
    listingId: "l1",
    salePrice: 50000,
    stockCap: 10,
    perBuyerLimit: 2,
    startsAt: at(DAY),
    endsAt: at(2 * DAY),
    idempotencyKey: "key-12345678",
  };

  it("Valid campaign is created and listed: sends the idempotency key, empty variant and no seller id", async () => {
    flashRpc.createCampaign.mockResolvedValue({ campaign: campaign() });
    const res = await createCampaign(input);
    expect(res.ok).toBe(true);
    expect(flashRpc.createCampaign).toHaveBeenCalledTimes(1);
    expect(flashRpc.createCampaign).toHaveBeenCalledWith({
      listingId: "l1",
      variantId: "",
      salePrice: 50000n,
      stockCap: 10n,
      perBuyerLimit: 2n,
      startsAt: ts(input.startsAt),
      endsAt: ts(input.endsAt),
      idempotencyKey: "key-12345678",
    });
  });

  it.each([
    [Code.PermissionDenied, "denied"],
    [Code.InvalidArgument, "invalid"],
    [Code.FailedPrecondition, "failed_precondition"],
    [Code.AlreadyExists, "already_exists"],
    [Code.Unavailable, "unavailable"],
  ])(
    "Foreign listing id is denied: ConnectError %s becomes %s and drops the server message",
    async (code, typed) => {
      flashRpc.createCampaign.mockRejectedValue(
        new ConnectError("srv msg", code),
      );
      const res = await createCampaign(input);
      expect(res).toMatchObject({ ok: false, code: typed });
      expect(JSON.stringify(res)).not.toContain("srv msg");
    },
  );
});

describe("cancelMyCampaign", () => {
  it("Another seller's campaign id is denied: request carries only the campaign id", async () => {
    flashRpc.cancelMyCampaign.mockRejectedValue(
      new ConnectError("nope", Code.PermissionDenied),
    );
    const res = await cancelMyCampaign("c-foreign");
    expect(flashRpc.cancelMyCampaign).toHaveBeenCalledWith({
      campaignId: "c-foreign",
    });
    expect(res).toMatchObject({ ok: false, code: "denied" });
  });

  it("Cancelling a campaign that started meanwhile is refused: FAILED_PRECONDITION becomes failed_precondition", async () => {
    flashRpc.cancelMyCampaign.mockRejectedValue(
      new ConnectError("started", Code.FailedPrecondition),
    );
    expect(await cancelMyCampaign("c1")).toMatchObject({
      ok: false,
      code: "failed_precondition",
    });
  });

  it("Cancelling a scheduled campaign: success returns the cancelled row", async () => {
    flashRpc.cancelMyCampaign.mockResolvedValue({
      campaign: campaign({ status: CampaignStatus.CANCELLED }),
    });
    const res = await cancelMyCampaign("c1");
    if (!res.ok) throw new Error("expected ok");
    expect(res.campaign.status).toBe(CampaignStatus.CANCELLED);
  });
});
