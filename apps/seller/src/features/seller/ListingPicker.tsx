"use client";

import { useEffect, useRef, useState } from "react";

import { Button } from "@fe-platform/ui/adapters/Button";
import { Checkbox } from "@fe-platform/ui/adapters/Checkbox";
import { Input } from "@fe-platform/ui/adapters/Input";
import { searchMyListingsAction } from "./actions";

export interface PickedListing {
  id: string;
  title: string;
}

const DEBOUNCE_MS = 300;

export function ListingPicker({
  selectedIds,
  onToggle,
  full = false,
  error,
}: {
  selectedIds: string[];
  onToggle: (l: PickedListing) => void;
  full?: boolean;
  error?: string;
}) {
  const [query, setQuery] = useState("");
  const [options, setOptions] = useState<PickedListing[] | null>(null);
  const [failed, setFailed] = useState("");
  const [tick, setTick] = useState(0);
  const immediate = useRef(true);

  // biome-ignore lint/correctness/useExhaustiveDependencies: tick re-runs the search on retry
  useEffect(() => {
    let stale = false;
    const t = setTimeout(
      async () => {
        const res = await searchMyListingsAction(query);
        if (stale) return;
        if (res.ok && res.data) {
          setFailed("");
          setOptions(
            res.data.page.items.map((l) => ({ id: l.id, title: l.title })),
          );
        } else {
          setFailed(
            res.ok || !res.error ? "Không tải được sản phẩm" : res.error,
          );
        }
      },
      immediate.current ? 0 : DEBOUNCE_MS,
    );
    return () => {
      stale = true;
      clearTimeout(t);
    };
  }, [query, tick]);

  return (
    <div className="space-y-2" data-testid="listing-picker">
      <Input
        label="Tìm sản phẩm"
        type="search"
        error={error}
        value={query}
        onChange={(e) => {
          immediate.current = false;
          setQuery(e.target.value);
        }}
      />
      {failed ? (
        <div role="alert" className="space-y-2">
          <p className="text-sm text-danger">{failed}</p>
          <Button
            type="button"
            variant="outline"
            onClick={() => {
              immediate.current = true;
              setTick((n) => n + 1);
            }}
          >
            Thử lại
          </Button>
        </div>
      ) : options === null ? null : options.length === 0 ? (
        <p className="text-sm text-text-secondary">Không tìm thấy sản phẩm</p>
      ) : (
        <ul className="max-h-56 space-y-2 overflow-y-auto rounded-xl border border-border-subtle p-3">
          {options.map((o) => {
            const checked = selectedIds.includes(o.id);
            return (
              <li key={o.id} data-testid="listing-picker-option">
                <Checkbox
                  label={o.title}
                  checked={checked}
                  disabled={full && !checked}
                  onCheckedChange={() => onToggle(o)}
                />
              </li>
            );
          })}
        </ul>
      )}
    </div>
  );
}
