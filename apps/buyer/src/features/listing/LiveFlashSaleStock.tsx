"use client";

import { unstable_rethrow } from "next/navigation";

import { formatMoney } from "@fe-platform/ui";
import { useEffect, useState } from "react";

import { getFlashSaleStockAction } from "@/components/flashsale/actions";

/** Plain (client-safe) shape of an active flash-sale campaign, resolved
 *  server-side on the PDP and passed in as a prop. */
export interface FlashSaleCampaignView {
  id: string;
  salePrice: number;
  stockCap: number;
  perBuyerLimit: number;
  stockSold: number;
  remaining: number;
}

const POLL_MS = 5000;

/**
 * Live flash-sale banner for the product detail page. When the listing has an
 * active campaign it shows the sale price and a remaining-stock meter, polling
 * promotion (via a server action → gateway) for the live remaining count.
 * Renders nothing when the listing is not on flash sale.
 */
export function LiveFlashSaleStock({
  listingId,
  campaign,
  currency = "VND",
}: {
  listingId: string;
  campaign?: FlashSaleCampaignView | null;
  currency?: string;
}) {
  const [remaining, setRemaining] = useState(campaign?.remaining ?? 0);
  const cap = campaign?.stockCap ?? 0;
  const campaignId = campaign?.id;

  useEffect(() => {
    if (!campaignId) return;
    let cancelled = false;

    async function poll() {
      try {
        const res = await getFlashSaleStockAction(campaignId as string);
        if (!cancelled) setRemaining(res.remaining);
      } catch (thrown) {
        unstable_rethrow(thrown);

        // best-effort live update; keep last known value
      }
    }

    poll();
    const timer = setInterval(poll, POLL_MS);
    return () => {
      cancelled = true;
      clearInterval(timer);
    };
  }, [campaignId]);

  if (!campaign) return null;

  const sold = Math.max(0, cap - remaining);
  const percentage =
    cap > 0 ? Math.min(100, Math.round((sold / cap) * 100)) : 0;
  const soldOut = remaining <= 0;

  return (
    <div
      data-listing-id={listingId}
      className="bg-surface-warning border border-border-warning-subtle rounded-xl p-3.5 my-3 shadow-xs"
    >
      <div className="flex items-center justify-between text-xs font-bold mb-1.5">
        <div className="flex items-center gap-1.5 text-text-warning">
          <span className="animate-bounce text-sm">🔥</span>
          <span className="uppercase tracking-wider">FLASH SALE</span>
        </div>
        <span className="text-action-primary font-extrabold text-base">
          {formatMoney(campaign.salePrice)}
        </span>
      </div>

      {/* Remaining-stock meter (e2e target). */}
      <div
        data-testid="flash-sale-stock"
        data-remaining={remaining}
        data-stock-cap={cap}
        className="relative w-full h-4 bg-border-warning-subtle rounded-full overflow-hidden shadow-inner"
      >
        <div
          className="h-full bg-gradient-to-r from-promo via-promo-dark to-danger rounded-full transition-all duration-700 ease-out"
          style={{ width: `${percentage}%` }}
        />
        <div className="absolute inset-0 flex items-center justify-center text-xs font-black text-text-inverse drop-shadow-on-image">
          {soldOut ? "ĐÃ BÁN HẾT" : `ĐÃ BÁN ${sold} / ${cap}`}
        </div>
      </div>

      <div className="text-xs text-text-warning mt-1.5 flex items-center justify-between">
        <span>⚡ Số lượng có hạn — cập nhật trực tiếp</span>
        <span className="font-semibold text-text-danger">
          Còn {remaining} sản phẩm
        </span>
      </div>
      {campaign.perBuyerLimit > 0 && (
        <p className="mt-1 text-xs font-semibold text-text-warning">
          {`Tối đa ${campaign.perBuyerLimit} sản phẩm mỗi người`}
        </p>
      )}
    </div>
  );
}
