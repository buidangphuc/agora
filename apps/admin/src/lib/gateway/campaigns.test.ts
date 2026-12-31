import { Timestamp } from "@bufbuild/protobuf";
import {
  Code,
  ConnectError,
  type ServiceImpl,
  createPromiseClient,
  createRouterTransport,
} from "@connectrpc/connect";
import { beforeEach, describe, expect, it, vi } from "vitest";

import {
  FlashSaleService,
  SubscriptionService,
} from "@fe-platform/contract/platform/promotion/v1/promotion_connect";
import {
  type CreateCampaignRequest,
  FlashSaleCampaign,
  PlanTier,
} from "@fe-platform/contract/platform/promotion/v1/promotion_pb";

import { createCampaign, listPlans } from "./campaigns.js";
import { makeClients } from "./client.js";

vi.mock("./client.js", () => ({ makeClients: vi.fn() }));
vi.mock("./session.js", () => ({ getToken: vi.fn(() => "test-token") }));

type FlashSaleImpl = ServiceImpl<typeof FlashSaleService>;
type SubscriptionImpl = ServiceImpl<typeof SubscriptionService>;

function fakeGateway(
  flash: Partial<FlashSaleImpl> = {},
  subs: Partial<SubscriptionImpl> = {},
) {
  const transport = createRouterTransport((router) => {
    router.service(FlashSaleService, flash);
    router.service(SubscriptionService, subs);
  });
  vi.mocked(makeClients).mockReturnValue({
    flashSale: createPromiseClient(FlashSaleService, transport),
    subscription: createPromiseClient(SubscriptionService, transport),
  } as never);
}

const START = new Date("2026-11-01T01:00:00.000Z");
const END = new Date("2026-11-01T05:00:00.000Z");

const campaign = new FlashSaleCampaign({
  id: "fs-1",
  listingId: "l-1",
  variantId: "v-1",
  salePrice: 99000n,
  stockCap: 50n,
  perBuyerLimit: 2n,
  stockSold: 7n,
  startsAt: Timestamp.fromDate(START),
  endsAt: Timestamp.fromDate(END),
});

const view = {
  id: "fs-1",
  listingId: "l-1",
  variantId: "v-1",
  salePrice: 99000,
  stockCap: 50,
  perBuyerLimit: 2,
  stockSold: 7,
  startsAt: START.toISOString(),
  endsAt: END.toISOString(),
  status: "unspecified",
  cancelledAt: "",
};

const input = {
  listingId: "l-1",
  variantId: "v-1",
  salePrice: 99000,
  stockCap: 50,
  perBuyerLimit: 2,
  startsAt: START,
  endsAt: END,
};

beforeEach(() => vi.clearAllMocks());

describe("listPlans", () => {
  it("maps tiers, prices and features", async () => {
    fakeGateway(
      {},
      {
        listPlans: () => ({
          plans: [
            {
              id: "p-free",
              name: PlanTier.FREE,
              price: 0n,
              limits: { maxListings: { unlimited: false, count: 10n } },
            },
            {
              id: "p-pro",
              name: PlanTier.PRO,
              price: 199000n,
              limits: {
                maxListings: { unlimited: true, count: 0n },
                prioritySupport: true,
              },
            },
            { id: "p-x", name: PlanTier.UNSPECIFIED, price: 1n },
          ],
        }),
      },
    );
    expect(await listPlans()).toEqual({
      status: "ok",
      plans: [
        {
          id: "p-free",
          tier: "free",
          price: 0,
          features: ["Đăng tối đa 10 tin"],
        },
        {
          id: "p-pro",
          tier: "pro",
          price: 199000,
          features: ["Đăng tin không giới hạn", "Hỗ trợ ưu tiên"],
        },
        { id: "p-x", tier: "unspecified", price: 1, features: [] },
      ],
    });
  });

  it("maps a failure to unavailable", async () => {
    fakeGateway(
      {},
      {
        listPlans() {
          throw new ConnectError("boom", Code.Unavailable);
        },
      },
    );
    expect(await listPlans()).toEqual({ status: "unavailable" });
  });
});

describe("createCampaign", () => {
  it("sends typed fields and returns the stored campaign", async () => {
    let seen: CreateCampaignRequest | undefined;
    fakeGateway({
      createCampaign(req) {
        seen = req;
        return { campaign };
      },
    });
    const res = await createCampaign(input);
    expect(seen?.listingId).toBe("l-1");
    expect(seen?.variantId).toBe("v-1");
    expect(seen?.salePrice).toBe(99000n);
    expect(seen?.stockCap).toBe(50n);
    expect(seen?.perBuyerLimit).toBe(2n);
    expect(seen?.startsAt?.toDate().toISOString()).toBe(START.toISOString());
    expect(seen?.endsAt?.toDate().toISOString()).toBe(END.toISOString());
    expect(res).toEqual({ status: "ok", campaign: view });
  });

  it("treats a response without a campaign as unavailable", async () => {
    fakeGateway({ createCampaign: () => ({}) });
    expect(await createCampaign(input)).toEqual({ status: "unavailable" });
  });

  it.each([
    [Code.Unauthenticated, "unauthenticated"],
    [Code.PermissionDenied, "forbidden"],
    [Code.InvalidArgument, "invalid"],
    [Code.NotFound, "not_found"],
    [Code.DeadlineExceeded, "timeout"],
    [Code.Unavailable, "unavailable"],
    [Code.Internal, "unavailable"],
  ] as const)("maps code %s to %s", async (code, status) => {
    fakeGateway({
      createCampaign() {
        throw new ConnectError("audit trail unavailable", code);
      },
    });
    const res = await createCampaign(input);
    expect(res).toEqual({ status });
    expect(JSON.stringify(res)).not.toContain("audit trail");
  });
});
