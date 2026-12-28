import type { ReactNode } from "react";

import { ShopRatingSummary } from "@/features/review/ShopRatingSummary";
import type { ViewShopRatingSummary } from "@/lib/gateway/reviews";
import { type ViewShop, shopHref, shopLabel } from "@/lib/gateway/shops";
import { Avatar } from "@fe-platform/ui/adapters/Avatar";
import { Card } from "@fe-platform/ui/adapters/Card";
import { Image } from "@fe-platform/ui/adapters/Image";
import { Link } from "@fe-platform/ui/adapters/Link";
import { Statistic } from "@fe-platform/ui/adapters/Statistic";
import { resolveShopTheme } from "./domain/shopTheme";

/**
 * One shop header for the product page (`compact`) and the storefront
 * (`hero`: banner, tagline and a stat row). Server component; the follow and
 * chat buttons are client leaves passed through `actions`. Only real data is
 * shown: the shop display name (fallback "Shop #<6 chars>" for an empty name)
 * and the shop rating summary. No response rate, tenure or "Online" text.
 */
export function ShopHeaderCard({
  sellerId,
  shop,
  province,
  summary,
  productCount,
  actions,
  variant = "compact",
}: {
  sellerId: string;
  shop: (Pick<ViewShop, "shopId" | "name"> & Partial<ViewShop>) | null;
  province?: string;
  summary: ViewShopRatingSummary;
  /** Hero only: number of products shown on the storefront. */
  productCount?: number;
  actions?: ReactNode;
  variant?: "compact" | "hero";
}) {
  const name = shopLabel(sellerId, shop?.name);

  if (variant === "compact") {
    return (
      <Card data-testid="shop-header-card" padded>
        <div className="flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between">
          <div className="flex min-w-0 items-center gap-4">
            <Avatar name={name} size="lg" />
            <div className="min-w-0 space-y-1.5">
              <h3
                data-testid="shop-name"
                className="truncate text-base font-semibold text-text-primary"
              >
                {name}
              </h3>
              <ShopRatingSummary summary={summary} />
            </div>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            {actions}
            <Link
              href={shopHref(sellerId, shop?.shopId)}
              variant="outline"
              size="xs"
            >
              Xem Shop
            </Link>
          </div>
        </div>
      </Card>
    );
  }

  const rated = summary.reviewCount > 0;
  const theme = resolveShopTheme(shop?.theme);
  return (
    <Card data-testid="shop-header-card" data-theme={theme.key}>
      {shop?.bannerUrl && (
        <Image
          src={shop.bannerUrl}
          alt="Ảnh bìa gian hàng"
          aspect="2/1"
          loading="eager"
          radius="none"
        />
      )}
      <div
        data-testid="shop-header-strip"
        aria-hidden={shop?.tagline ? undefined : true}
        className={`border-b border-border-subtle ${theme.headerBg} ${theme.headerText} ${shop?.tagline ? "px-5 py-3" : "h-2"}`}
      >
        {shop?.tagline && <p className="text-sm font-medium">{shop.tagline}</p>}
      </div>
      <div className="grid grid-cols-1 gap-6 p-6 md:grid-cols-12 md:items-center">
        <div className="flex min-w-0 items-center gap-4 md:col-span-5">
          <Avatar name={name} size="xl" />
          <div className="min-w-0 space-y-3">
            <h1
              data-testid="shop-name"
              className="truncate text-xl font-semibold text-text-primary"
            >
              {name}
            </h1>
            {province && (
              <p className="text-sm text-text-secondary">Gửi từ {province}</p>
            )}
            <div className="flex flex-wrap items-center gap-2">{actions}</div>
          </div>
        </div>
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 md:col-span-7">
          {productCount !== undefined && (
            <Statistic title="Sản phẩm" value={productCount} />
          )}
          <div data-testid="shop-rating-summary">
            {rated ? (
              <Statistic
                title="Đánh giá"
                value={summary.averageRating.toFixed(1)}
                suffix={`/ 5.0 (${summary.reviewCount} đánh giá)`}
              />
            ) : (
              <Statistic title="Đánh giá" value="Chưa có đánh giá" />
            )}
          </div>
        </div>
      </div>
    </Card>
  );
}
