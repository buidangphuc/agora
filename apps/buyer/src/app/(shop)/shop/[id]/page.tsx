import type { Metadata } from "next";
import { redirect } from "next/navigation";

import { parseSort } from "@/features/listing/domain/pdp";
import { BundleCard } from "@/features/shop/BundleCard";
import { ShopStorefrontView } from "@/features/shop/ShopStorefrontView";
import { isFollowing } from "@/lib/gateway/engagement";
import {
  type ViewListing,
  getListings,
  listBundlesBySeller,
  listFeaturedListings,
} from "@/lib/gateway/listings";
import { getShopRatingSummary } from "@/lib/gateway/reviews";
import { searchListings } from "@/lib/gateway/search";
import { getPrincipal } from "@/lib/gateway/session";
import { type ViewShop, shopHref, shopLabel } from "@/lib/gateway/shops";
import { getPublicBadges } from "@/lib/gateway/verification";
import { pageMetadata } from "@/lib/seo";
import { loadAdminUnits } from "@fe-platform/contract/admin-units";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Link } from "@fe-platform/ui/adapters/Link";
import { Tag } from "@fe-platform/ui/adapters/Tag";

import { resolveShop } from "./data";

export const dynamic = "force-dynamic";

function isInactive(status: ViewShop["status"]): boolean {
  return status === "closed" || status === "suspended";
}

export async function generateMetadata(props: {
  params: Promise<{ id: string }>;
}): Promise<Metadata> {
  const { id } = await props.params;
  const found = await resolveShop(id);
  const shop = found.kind === "found" ? found.shop : null;
  const name = shopLabel(shop?.ownerId ?? id, shop?.name);
  const inactive = shop !== null && isInactive(shop.status);
  const metadata = pageMetadata({
    title: name,
    description:
      (!inactive && shop?.tagline?.trim()) || `Cửa hàng ${name} trên Agora`,
    path: shopHref(id, shop?.shopId),
    image: (!inactive && shop?.bannerUrl) || undefined,
  });
  return inactive ? { ...metadata, robots: { index: false } } : metadata;
}

function withQuery(
  path: string,
  searchParams: Record<string, string | string[] | undefined>,
): string {
  const query = new URLSearchParams(
    Object.entries(searchParams).flatMap(([key, value]) =>
      [value ?? []].flat().map((v) => [key, v]),
    ),
  ).toString();
  return query ? `${path}?${query}` : path;
}

async function provinceName(code: number): Promise<string | undefined> {
  const units = await loadAdminUnits().catch(() => []);
  return units.find((p) => Number(p.code) === code)?.name;
}

export default async function ShopPage(props: {
  params: Promise<{ id: string }>;
  searchParams: Promise<Record<string, string | string[] | undefined>>;
}) {
  const searchParams = await props.searchParams;
  const params = await props.params;
  const found = await resolveShop(params.id);
  if (found.kind === "unavailable") {
    return (
      <section className="py-2">
        <Alert
          type="error"
          title="Không tải được gian hàng"
          description="Hệ thống gian hàng tạm thời không phản hồi. Vui lòng thử lại."
          action={
            <Link
              href={withQuery(`/shop/${params.id}`, searchParams)}
              variant="secondary"
              size="sm"
            >
              Thử lại
            </Link>
          }
        />
      </section>
    );
  }
  const profile = found.kind === "found" ? found.shop : null;
  if (profile && profile.shopId !== params.id) {
    redirect(withQuery(`/shop/${profile.shopId}`, searchParams));
  }
  const ownerId = profile?.ownerId ?? params.id;
  if (profile && isInactive(profile.status)) {
    return (
      <section className="py-2">
        <h1 className="mb-3 text-lg font-bold text-text-primary">
          {shopLabel(ownerId, profile.name)}
        </h1>
        <Alert type="info" description="Cửa hàng hiện không hoạt động" />
      </section>
    );
  }
  const me = getPrincipal();
  const [shop, following, featuredIds, bundles, summary, badges, province] =
    await Promise.all([
      // Only this seller's published listings: the search service filters by seller_id
      // (ListListings has no seller filter, and its first page holds other shops' items).
      searchListings("", { sellerId: ownerId }).catch(() => ({ items: [] })),
      me ? isFollowing(ownerId) : Promise.resolve(false),
      profile ? listFeaturedListings(profile.shopId) : Promise.resolve([]),
      listBundlesBySeller(ownerId),
      getShopRatingSummary(ownerId),
      getPublicBadges([ownerId]).catch(() => new Map<string, boolean>()),
      profile ? provinceName(profile.province) : Promise.resolve(undefined),
    ]);
  const verified = badges.get(ownerId) === true;

  const listed = new Set(shop.items.map((l) => l.id));
  const missing = [...new Set(featuredIds)].filter((id) => !listed.has(id));
  const fetched =
    missing.length > 0
      ? await getListings(missing).catch(() => new Map<string, ViewListing>())
      : new Map<string, ViewListing>();
  const fetchedFeatured = missing.flatMap((id) => fetched.get(id) ?? []);

  return (
    <section className="py-2">
      {verified && <Tag color="success">Đã xác minh</Tag>}
      <ShopStorefrontView
        sellerId={ownerId}
        listings={shop.items}
        loggedIn={me !== null}
        initialFollowing={following}
        shop={profile}
        province={province}
        featuredIds={featuredIds}
        summary={summary}
        sort={parseSort(searchParams.sort)}
        fetchedFeatured={fetchedFeatured}
      />

      {/* ── Bundles / combos offered by this shop ── */}
      {bundles.length > 0 && (
        <div className="mt-6 rounded-xs border border-border-subtle bg-surface-card p-5 shadow-2xs">
          <h2 className="mb-3 text-sm font-bold text-text-primary">
            🧩 Combo tiết kiệm ({bundles.length})
          </h2>
          <ul className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3">
            {bundles.map((b) => (
              <BundleCard
                key={b.id}
                bundle={b}
                shopListings={shop.items}
                shopId={params.id}
              />
            ))}
          </ul>
        </div>
      )}
    </section>
  );
}
