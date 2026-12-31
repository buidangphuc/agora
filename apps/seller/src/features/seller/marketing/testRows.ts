import type { MyCampaignRow, MyVoucherRow } from "@/lib/gateway/promotion";
import { DiscountType } from "@fe-platform/contract/platform/promotion/v1/promotion_pb";
import { CampaignStatus } from "@fe-platform/contract/platform/promotion/v1/promotion_pb";

export function voucherRow(over: Partial<MyVoucherRow> = {}): MyVoucherRow {
  return {
    id: "v1",
    code: "GIAM10",
    discountType: DiscountType.PERCENT,
    discountValue: 10,
    minSpend: 0,
    maxDiscount: 0,
    quota: 100,
    used: 3,
    startsAt: "2030-01-01T00:00:00Z",
    endsAt: "2030-02-01T00:00:00Z",
    active: true,
    state: "active",
    ...over,
  };
}

export function campaignRow(
  over: Partial<MyCampaignRow> & { status?: CampaignStatus } = {},
): MyCampaignRow {
  const status = over.status ?? CampaignStatus.SCHEDULED;
  const cap = over.stockCap ?? 10;
  const sold = over.stockSold ?? 0;
  return {
    id: "c1",
    listingId: "lst-1",
    variantId: "",
    salePrice: 50000,
    stockCap: cap,
    perBuyerLimit: 0,
    stockSold: sold,
    soldText: `${sold}/${cap}`,
    startsAt: "2030-01-01T00:00:00Z",
    endsAt: "2030-02-01T00:00:00Z",
    ...over,
    status,
  };
}
