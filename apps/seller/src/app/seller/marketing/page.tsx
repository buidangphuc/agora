import { SellerPagination } from "@/features/seller/SellerPagination";
import {
  type MarketingTab,
  type SearchParams,
  buildListHref,
  cursorParams,
  parseMarketingParams,
} from "@/features/seller/domain/listParams";
import { FlashSaleTab } from "@/features/seller/marketing/FlashSaleTab";
import { VoucherTab } from "@/features/seller/marketing/VoucherTab";
import { getListings } from "@/lib/gateway/listings";
import { listMyCampaigns, listMyShopVouchers } from "@/lib/gateway/promotion";
import { getPrincipal, hasScope } from "@/lib/gateway/session";
import { CampaignStatus } from "@fe-platform/contract/platform/promotion/v1/promotion_pb";
import { labelOf } from "@fe-platform/contract/views/labels";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { FilterBar } from "@fe-platform/ui/adapters/FilterBar";
import { Link } from "@fe-platform/ui/adapters/Link";
import { PageHeader } from "@fe-platform/ui/adapters/PageHeader";
import { Tabs } from "@fe-platform/ui/adapters/Tabs";

export const dynamic = "force-dynamic";

export const metadata = { title: "Marketing" };

const BASE = "/seller/marketing";

const TABS: { id: MarketingTab; label: string }[] = [
  { id: "voucher", label: "Voucher của shop" },
  { id: "flashsale", label: "Flash sale" },
];

const STATUS_FILTERS: { id: string; label: string }[] = [
  { id: "all", label: "Tất cả" },
  { id: "scheduled", label: labelOf("campaignStatus", "scheduled") },
  { id: "active", label: labelOf("campaignStatus", "active") },
  { id: "ended", label: labelOf("campaignStatus", "ended") },
  { id: "cancelled", label: labelOf("campaignStatus", "cancelled") },
];

const STATUS_ENUM: Record<string, CampaignStatus> = {
  scheduled: CampaignStatus.SCHEDULED,
  active: CampaignStatus.ACTIVE,
  ended: CampaignStatus.ENDED,
  cancelled: CampaignStatus.CANCELLED,
};

function TabError({ retryHref }: { retryHref: string }) {
  return (
    <div className="space-y-3">
      <Alert
        type="error"
        description="Không tải được danh sách. Vui lòng thử lại."
      />
      <Link href={retryHref} variant="outline" size="xs">
        Thử lại
      </Link>
    </div>
  );
}

export default async function MarketingPage({
  searchParams,
}: {
  searchParams: Promise<SearchParams>;
}) {
  if (!getPrincipal()) redirectGuestToLogin(BASE);
  if (!hasScope("listing.write")) return null;

  const params = parseMarketingParams(await searchParams);
  const { tab, cursor, status } = params;
  const tabHref = (t: MarketingTab) => buildListHref(BASE, { tab: t });
  let body: React.ReactNode;

  if (tab === "voucher") {
    const res = await listMyShopVouchers({ cursor });
    body = !res.ok ? (
      <TabError retryHref={tabHref("voucher")} />
    ) : (
      <>
        <VoucherTab rows={res.items} />
        <SellerPagination
          mode="cursor"
          pathname={BASE}
          params={cursorParams(params, { tab })}
          nextCursor={res.nextCursor}
        />
      </>
    );
  } else {
    const res = await listMyCampaigns({
      cursor,
      statuses: STATUS_ENUM[status] ? [STATUS_ENUM[status]] : [],
    });
    if (!res.ok) {
      body = <TabError retryHref={tabHref("flashsale")} />;
    } else {
      const listings = await getListings(
        res.items.map((r) => r.listingId),
      ).catch(() => null);
      const titles: Record<string, string> = {};
      for (const [id, l] of listings ?? []) {
        if (l.title) titles[id] = l.title;
      }
      body = (
        <>
          <FilterBar
            label="Lọc trạng thái"
            filters={STATUS_FILTERS}
            current={status}
            hrefFor={(id) => buildListHref(BASE, { tab, status: id })}
          />
          <FlashSaleTab rows={res.items} titles={titles} />
          <SellerPagination
            mode="cursor"
            pathname={BASE}
            params={cursorParams(params, { tab, status })}
            nextCursor={res.nextCursor}
          />
        </>
      );
    }
  }

  return (
    <div className="space-y-6">
      <PageHeader
        app="work"
        title="Marketing"
        description="Voucher của shop và flash sale của bạn."
      />
      <Tabs
        label="Marketing"
        activeId={tab}
        hrefFor={(id) => tabHref(id as MarketingTab)}
        items={TABS}
      />
      {body}
    </div>
  );
}
