"use client";

import { useState } from "react";

import { Button } from "@fe-platform/ui/adapters/Button";
import { Link } from "@fe-platform/ui/adapters/Link";
import { ListingPicker, type PickedListing } from "./ListingPicker";
import { addFeatured, moveFeatured } from "./domain/shopBranding";

export function FeaturedListingsPicker({
  value,
  titles,
  limit = null,
  onChange,
}: {
  value: string[];
  titles: Record<string, string>;
  limit?: number | null;
  onChange: (ids: string[]) => void;
}) {
  const [known, setKnown] = useState<Record<string, string>>({});
  const full = limit !== null && value.length >= limit;

  function toggle(l: PickedListing) {
    setKnown((k) => ({ ...k, [l.id]: l.title }));
    if (value.includes(l.id)) {
      onChange(value.filter((v) => v !== l.id));
      return;
    }
    const added = addFeatured(value, l.id, limit);
    if (added.ok) onChange(added.ids);
  }

  return (
    <fieldset className="m-0 space-y-3 border-0 p-0">
      <legend className="text-sm font-semibold text-text-primary">
        Sản phẩm nổi bật
      </legend>
      {limit === 0 ? (
        <p className="text-sm text-text-secondary">
          Gói của bạn chưa có chỗ cho sản phẩm nổi bật.{" "}
          <Link href="/seller/plans">Xem gói đăng ký</Link>
        </p>
      ) : (
        full && <p className="text-sm">Tối đa {limit} sản phẩm nổi bật.</p>
      )}
      <ListingPicker selectedIds={value} full={full} onToggle={toggle} />
      <ul className="space-y-1">
        {value.map((id, i) => {
          const title = titles[id] ?? known[id];
          return (
            <li key={id} className="flex items-center gap-2">
              <span className="min-w-0 flex-1">
                {title ?? "Không còn khả dụng"}
              </span>
              <Button
                type="button"
                variant="ghost"
                aria-label={`Lên ${title ?? id}`}
                disabled={i === 0}
                onClick={() => onChange(moveFeatured(value, i, -1))}
              >
                ↑
              </Button>
              <Button
                type="button"
                variant="ghost"
                aria-label={`Xuống ${title ?? id}`}
                disabled={i === value.length - 1}
                onClick={() => onChange(moveFeatured(value, i, 1))}
              >
                ↓
              </Button>
              <Button
                type="button"
                variant="ghost"
                aria-label={`Xóa ${title ?? id}`}
                onClick={() => onChange(value.filter((v) => v !== id))}
              >
                ×
              </Button>
            </li>
          );
        })}
      </ul>
    </fieldset>
  );
}
