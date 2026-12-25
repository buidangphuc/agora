import { Timestamp } from "@bufbuild/protobuf";
import { createRouterTransport } from "@connectrpc/connect";
import { VoucherRefusal } from "@fe-platform/contract/platform/promotion/v1/voucher_refusal_pb";
import { beforeEach, describe, expect, it, vi } from "vitest";

import {
  FlashSaleService,
  VoucherService,
} from "@fe-platform/contract/platform/promotion/v1/promotion_connect";
import {
  GetActiveFlashSaleResponse,
  GetFlashSaleStockResponse,
  ListVouchersResponse,
  type ValidateAndReserveRequest,
  ValidateAndReserveResponse,
} from "@fe-platform/contract/platform/promotion/v1/promotion_pb";

const wire = vi.hoisted(() => ({ transport: {} as unknown }));

vi.mock("@connectrpc/connect-node", () => ({
  createConnectTransport: () => wire.transport,
}));
vi.mock("./session.js", () => ({
  getToken: () => "test-token",
  getPrincipal: () => ({ id: "u1", name: "U", scopes: [] }),
}));

import {
  DiscountType,
  VoucherKind,
  VoucherScope,
  getActiveFlashSale,
  getFlashSaleStock,
  listVouchers,
  previewVoucher,
} from "./promotion.js";

const previews: ValidateAndReserveRequest[] = [];
const voucherSellers: string[] = [];

beforeEach(() => {
  previews.length = 0;
  voucherSellers.length = 0;
  wire.transport = createRouterTransport(({ service }) => {
    service(FlashSaleService, {
      getActiveFlashSale: (req) =>
        req.listingId === "l1"
          ? new GetActiveFlashSaleResponse({
              active: true,
              campaign: {
                id: "fs1",
                listingId: "l1",
                variantId: "v2",
                salePrice: 499000n,
                stockCap: 50n,
                perBuyerLimit: 2n,
                stockSold: 3n,
              },
            })
          : new GetActiveFlashSaleResponse({ active: false }),
      getFlashSaleStock: (req) =>
        new GetFlashSaleStockResponse(
          req.campaignId === "fs1" ? { remaining: 47n, stockCap: 50n } : {},
        ),
    });
    service(VoucherService, {
      validateAndReserve: (req) => {
        previews.push(req);
        return new ValidateAndReserveResponse({
          valid: true,
          discountAmount: 30000n,
          voucherId: "v1",
          scope: VoucherScope.PLATFORM,
        });
      },
      listVouchers: (req) => {
        voucherSellers.push(req.sellerId);
        return new ListVouchersResponse({
          vouchers: [
            {
              id: "v1",
              code: "SAVE10",
              scope: VoucherScope.SHOP,
              sellerId: "s1",
              discountType: DiscountType.PERCENT,
              discountValue: 10n,
              minSpend: 200000n,
              maxDiscount: 50000n,
              quota: 100n,
              used: 7n,
              startsAt: Timestamp.fromDate(
                new Date("2026-10-11T05:00:00.000Z"),
              ),
              endsAt: Timestamp.fromDate(new Date("2026-10-31T05:00:00.000Z")),
              kind: VoucherKind.STANDARD,
              ownerUserId: "",
            },
          ],
        });
      },
    });
  });
});

describe("flash sale over the generated contract", () => {
  it("getActiveFlashSale maps a generated campaign", async () => {
    await expect(getActiveFlashSale("l1")).resolves.toEqual({
      active: true,
      campaign: {
        id: "fs1",
        listingId: "l1",
        variantId: "v2",
        salePrice: 499000,
        stockCap: 50,
        perBuyerLimit: 2,
        stockSold: 3,
        remaining: 47,
      },
    });
    await expect(getActiveFlashSale("l2")).resolves.toEqual({
      active: false,
      campaign: undefined,
    });
  });

  it("getFlashSaleStock sends the campaign id and maps the polled numbers", async () => {
    await expect(getFlashSaleStock("fs1")).resolves.toEqual({
      remaining: 47,
      stockCap: 50,
    });
  });
});

describe("vouchers over the generated contract", () => {
  it("previewVoucher maps a valid answer", async () => {
    await expect(previewVoucher(" SAVE10 ", 300000, "s1")).resolves.toEqual({
      valid: true,
      refusal: VoucherRefusal.UNSPECIFIED,
      discountAmount: 30000,
      voucherId: "v1",
    });
    expect(previews.map((r) => r.toJson())).toEqual([
      {
        reservationId: "preview:u1:SAVE10",
        code: "SAVE10",
        buyerId: "u1",
        cartSubtotal: "300000",
        sellerId: "s1",
      },
    ]);
  });

  it("listVouchers maps every card field", async () => {
    await expect(listVouchers("s1")).resolves.toEqual([
      {
        id: "v1",
        code: "SAVE10",
        scope: VoucherScope.SHOP,
        scopeText: "Shop",
        sellerId: "s1",
        discountType: DiscountType.PERCENT,
        discountTypeText: "Giảm %",
        discountValue: 10,
        minSpend: 200000,
        maxDiscount: 50000,
        quota: 100,
        used: 7,
        startsAt: "11/10/2026",
        endsAt: "31/10/2026",
        kind: VoucherKind.STANDARD,
        ownerUserId: "",
        savable: false,
        saved: false,
      },
    ]);
    expect(voucherSellers).toEqual(["s1"]);
  });
});
