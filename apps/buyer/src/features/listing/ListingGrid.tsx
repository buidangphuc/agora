"use client";

import type { ViewListing } from "@/lib/gateway/listings";
import { randomId } from "@fe-platform/analytics/dispatcher";
import { Card } from "@fe-platform/ui/adapters/Card";
import { Empty } from "@fe-platform/ui/adapters/Empty";
import { useState } from "react";
import { ListingCard } from "./ListingCard";
import { LISTING_GRID_CLASS } from "./domain/gridClass";

export function ListingGrid({
  listings,
  empty = "Không tìm thấy sản phẩm nào phù hợp.",
  placementId,
  impressionId,
  modelVersion,
  query,
}: {
  listings: ViewListing[];
  empty?: string;
  placementId?: string;
  impressionId?: string;
  modelVersion?: string;
  query?: string;
}) {
  // One group id per list instance (per mount); not rendered, so SSR-safe.
  const [groupId] = useState(randomId);
  if (listings.length === 0) {
    return (
      <Card>
        <Empty
          description={
            <>
              <span className="block font-semibold text-text-primary">
                {empty}
              </span>
              <span className="mt-1 block text-xs">
                Hãy thử từ khóa khác hoặc thay đổi bộ lọc để tìm sản phẩm bạn
                muốn.
              </span>
            </>
          }
        />
      </Card>
    );
  }

  return (
    <div className={LISTING_GRID_CLASS}>
      {listings.map((l, index) => (
        <ListingCard
          key={l.id}
          listing={l}
          placementId={placementId}
          impressionId={impressionId}
          modelVersion={modelVersion}
          query={query}
          groupId={groupId}
          position={index + 1}
        />
      ))}
    </div>
  );
}
