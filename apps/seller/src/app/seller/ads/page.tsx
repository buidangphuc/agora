import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";

import { AdCampaignForm } from "@/features/seller/AdCampaignForm";
import { AdCampaignTable } from "@/features/seller/AdCampaignTable";
import { LinkButton } from "@/features/seller/LinkButton";
import { SellerPagination } from "@/features/seller/SellerPagination";
import {
  type SearchParams,
  buildListHref,
  parseListParams,
  slicePage,
} from "@/features/seller/domain/listParams";
import { getListings } from "@/lib/gateway/listings";
import { listMyAdCampaigns } from "@/lib/gateway/promotion";
import { getPrincipal, hasScope } from "@/lib/gateway/session";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from "@fe-platform/ui/adapters/Card";
import { PageHeader } from "@fe-platform/ui/adapters/PageHeader";

export const dynamic = "force-dynamic";

export const metadata = { title: "Quảng cáo" };

const PAGE_SIZE = 20;

export default async function SellerAdsPage({
  searchParams,
}: {
  searchParams?: Promise<SearchParams>;
}) {
  const sp = (await searchParams) ?? {};
  if (!getPrincipal()) redirectGuestToLogin("/seller/ads", sp);
  if (!hasScope("listing.write")) return null;

  const { page } = parseListParams(sp);
  const result = await listMyAdCampaigns();
  const visible = result.ok ? slicePage(result.campaigns, page, PAGE_SIZE) : [];
  const listings = await getListings(visible.map((c) => c.listingId)).catch(
    () => null,
  );
  const here = buildListHref("/seller/ads", { page });

  return (
    <>
      <PageHeader
        app="work"
        title="Quảng cáo sản phẩm"
        description="Tạo chiến dịch để sản phẩm xuất hiện ở vị trí được tài trợ."
      />
      <AdCampaignForm limits={result.ok ? result.limits : undefined} />
      <Card>
        <CardHeader>
          <CardTitle>Chiến dịch của bạn</CardTitle>
        </CardHeader>
        <CardContent>
          <div className="space-y-4">
            {result.ok ? (
              <>
                <AdCampaignTable
                  campaigns={visible.map((c) => ({
                    ...c,
                    listingTitle:
                      listings?.get(c.listingId)?.title || c.listingId,
                  }))}
                />
                <SellerPagination
                  current={page}
                  total={result.campaigns.length}
                  pageSize={PAGE_SIZE}
                  hrefFor={(p) => buildListHref("/seller/ads", { page: p })}
                />
              </>
            ) : (
              <Alert
                type="error"
                description="Không tải được chiến dịch"
                action={
                  <LinkButton href={here} size="sm">
                    Thử lại
                  </LinkButton>
                }
              />
            )}
          </div>
        </CardContent>
      </Card>
    </>
  );
}
