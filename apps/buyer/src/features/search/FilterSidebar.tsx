import Link from "next/link";

import type { ViewCategory } from "@/lib/gateway/listings";
import type { ViewAttributeFacet, ViewFacets } from "@/lib/gateway/search";
import { Card } from "@fe-platform/ui/adapters/Card";
import { focusRing } from "@fe-platform/ui/adapters/focus";
import { FilterDrawer } from "./FilterDrawer";
import { PriceRangeForm } from "./PriceRangeForm";
import {
  attributeGroupLabel,
  attributeValueLabel,
} from "./domain/attributeLabels";
import {
  type SearchState,
  activeFilterCount,
  buildSearchHref,
  parseSearchParams,
  toggleAttr,
} from "./domain/url";

function formatVnd(n: number): string {
  return `${n.toLocaleString("vi-VN")}₫`;
}

/**
 * A price-range facet key: "min-max" (closed) or "min+" / "min-" (open-ended, which is what
 * search emits for the top bucket, e.g. "1000000+").
 */
function parsePriceKey(key: string): { min: number; max: number | undefined } {
  const match = /^(\d+)(?:-(\d*)|\+)?$/.exec(key);
  if (!match) return { min: 0, max: undefined };
  return {
    min: Number(match[1]),
    max: match[2] ? Number(match[2]) : undefined,
  };
}

/** Human label for a price-range facet key like "0-100000" or "1000000+". */
function priceRangeLabel(key: string): string {
  const { min, max } = parsePriceKey(key);
  if (!max) return `Trên ${formatVnd(min)}`;
  if (min === 0) return `Dưới ${formatVnd(max)}`;
  return `${formatVnd(min)} - ${formatVnd(max)}`;
}

/** Parse a price-range facet key into the minPrice / maxPrice URL values. */
function priceRangeValues(key: string): {
  minPrice: number | undefined;
  maxPrice: number | undefined;
} {
  const { min, max } = parsePriceKey(key);
  return {
    minPrice: min > 0 ? min : undefined,
    maxPrice: max && max > 0 ? max : undefined,
  };
}

/** Canonical "min-max" key for the applied price filter (matches the facet keys). */
function currentPriceKey(min?: number, max?: number): string {
  return `${min ?? 0}-${max ?? ""}`;
}

/** Facet key in the same "min-max" shape as `currentPriceKey`. */
function normalizePriceKey(key: string): string {
  const { min, max } = parsePriceKey(key);
  return `${min}-${max ?? ""}`;
}

function ratingFloor(key: string): 3 | 4 | undefined {
  if (key === "4") return 4;
  if (key === "3") return 3;
  return undefined;
}

function Bucket({
  href,
  dataKey,
  label,
  count,
  active,
}: {
  href: string;
  dataKey: string;
  label: React.ReactNode;
  count: number;
  active: boolean;
}) {
  return (
    <Link
      href={href}
      data-testid="facet-bucket"
      data-key={dataKey}
      data-active={active ? "true" : "false"}
      aria-current={active ? "true" : undefined}
      className={`flex min-h-touch w-full items-center justify-between gap-3 rounded-xl px-3 text-left text-sm transition duration-150 ${focusRing} ${
        active
          ? "bg-surface-muted font-semibold text-action-primary"
          : "text-text-primary hover:bg-surface-muted hover:text-action-primary"
      }`}
    >
      <span className="flex min-w-0 items-center gap-3">
        <span
          aria-hidden="true"
          className={`grid h-5 w-5 shrink-0 place-items-center rounded-md border text-xs leading-none ${
            active
              ? "border-action-primary bg-action-primary text-text-inverse"
              : "border-border-strong bg-surface-card"
          }`}
        >
          {active ? "✓" : ""}
        </span>
        <span className="truncate">{label}</span>
      </span>
      <span className="shrink-0 text-xs text-text-secondary">({count})</span>
    </Link>
  );
}

function Group({
  title,
  testId,
  children,
}: {
  title: string;
  testId?: string;
  children: React.ReactNode;
}) {
  return (
    <section
      data-testid={testId}
      className="space-y-2 border-t border-border-subtle pt-5 first:border-t-0 first:pt-0"
    >
      <h3 className="px-1 text-sm font-semibold text-text-primary">{title}</h3>
      {children}
    </section>
  );
}

export interface FilterSidebarProps {
  facets: ViewFacets;
  categories: ViewCategory[];
  currentCategory?: string;
  currentSeller?: string;
  currentMinPrice?: number;
  currentMaxPrice?: number;
  currentMinRating?: 3 | 4;
  /** Selected dynamic facets: filter key (`tag.x` / `sku.x`) -> tag slugs. */
  currentAttrs?: Record<string, string[]>;
  /** Keyword and sort to carry through every filter link (additive). */
  currentQuery?: string;
  currentSort?: string;
  /** sellerId -> shop name for the seller facet (additive); falls back to the id. */
  sellerNames?: Record<string, string>;
}

/**
 * Dynamic classifier facets as link groups. Variant (sku) groups come first and
 * win over an SPU tag group of the same name, so "Màu sắc" is offered once and
 * matches an in-stock variant. Each bucket toggles its slug in the group's
 * `tag.<group>` / `sku.<group>` URL param (OR inside a group, AND across groups).
 */
function AttributeGroups({
  facets,
  state,
}: {
  facets: ViewFacets;
  state: SearchState;
}) {
  const skuGroups = new Set(facets.skus.map((g) => g.group));
  const groups: { prefix: "sku" | "tag"; facet: ViewAttributeFacet }[] = [
    ...facets.skus.map((facet) => ({ prefix: "sku" as const, facet })),
    ...facets.tags
      .filter((g) => !skuGroups.has(g.group))
      .map((facet) => ({ prefix: "tag" as const, facet })),
  ];
  return (
    <>
      {groups.map(({ prefix, facet }) => {
        const key = `${prefix}.${facet.group}`;
        const selected = state.attrs[key] ?? [];
        return (
          <Group
            key={key}
            title={attributeGroupLabel(facet.group)}
            testId={`facet-${prefix}-${facet.group}`}
          >
            <div className="space-y-1">
              {facet.buckets.map((b) => {
                const active = selected.includes(b.key);
                return (
                  <Bucket
                    key={b.key}
                    href={buildSearchHref(state, {
                      attrs: toggleAttr(state.attrs, key, b.key),
                    })}
                    dataKey={b.key}
                    label={attributeValueLabel(facet.group, b.key)}
                    count={b.count}
                    active={active}
                  />
                );
              })}
            </div>
          </Group>
        );
      })}
    </>
  );
}

function FilterContent({
  facets,
  categories,
  state,
  sellerNames,
  idPrefix,
  showSubmit,
}: {
  facets: ViewFacets;
  categories: ViewCategory[];
  state: SearchState;
  sellerNames: Record<string, string>;
  idPrefix: string;
  showSubmit: boolean;
}) {
  const href = (changes: Parameters<typeof buildSearchHref>[1]) =>
    buildSearchHref(state, changes);
  const categoryName = (id: string) =>
    categories.find((c) => c.id === id)?.name || id;
  const priceKey = currentPriceKey(state.minPrice, state.maxPrice);

  const hidden: Record<string, string> = {};
  if (state.q) hidden.q = state.q;
  if (state.category) hidden.category = state.category;
  if (state.seller) hidden.seller = state.seller;
  if (state.sort !== "relevance") hidden.sort = state.sort;

  return (
    <div className="space-y-5">
      {facets.categories.length > 0 && (
        <Group title="Danh mục" testId="facet-categories">
          <div className="max-h-72 space-y-1 overflow-y-auto">
            {facets.categories.map((b) => {
              const active = state.category === b.key;
              return (
                <Bucket
                  key={b.key}
                  href={href({ category: active ? "" : b.key })}
                  dataKey={b.key}
                  label={categoryName(b.key)}
                  count={b.count}
                  active={active}
                />
              );
            })}
          </div>
        </Group>
      )}

      {facets.priceRanges.length > 0 && (
        <Group title="Khoảng giá" testId="facet-price_ranges">
          <div className="space-y-1">
            {facets.priceRanges.map((b) => {
              const active = priceKey === normalizePriceKey(b.key);
              return (
                <Bucket
                  key={b.key}
                  href={href(
                    active
                      ? { minPrice: undefined, maxPrice: undefined }
                      : priceRangeValues(b.key),
                  )}
                  dataKey={b.key}
                  label={priceRangeLabel(b.key)}
                  count={b.count}
                  active={active}
                />
              );
            })}
          </div>
        </Group>
      )}

      {facets.ratings.length > 0 && (
        <Group title="Đánh giá" testId="facet-ratings">
          <div className="space-y-1">
            {facets.ratings.map((b) => {
              const floor = ratingFloor(b.key);
              if (!floor) return null;
              const active = state.minRating === floor;
              return (
                <Bucket
                  key={b.key}
                  href={href({ minRating: active ? undefined : floor })}
                  dataKey={b.key}
                  label={`Từ ${floor} sao`}
                  count={b.count}
                  active={active}
                />
              );
            })}
          </div>
        </Group>
      )}

      <AttributeGroups facets={facets} state={state} />

      <Group title="Tự nhập giá">
        <PriceRangeForm
          id={`${idPrefix}-price-form`}
          hidden={hidden}
          minPrice={state.minPrice}
          maxPrice={state.maxPrice}
          showSubmit={showSubmit}
        />
      </Group>

      {facets.sellers.length > 0 && (
        <Group title="Nơi bán" testId="facet-sellers">
          <div className="space-y-1">
            {facets.sellers.map((b) => {
              const active = state.seller === b.key;
              return (
                <Bucket
                  key={b.key}
                  href={href({ seller: active ? "" : b.key })}
                  dataKey={b.key}
                  label={sellerNames[b.key] ?? b.key}
                  count={b.count}
                  active={active}
                />
              );
            })}
          </div>
        </Group>
      )}
    </div>
  );
}

/**
 * Search filters: facet buckets as plain links (work without JavaScript, URL
 * state, counts beside each bucket) plus a custom price-range form. From 1024px
 * up it is an inline card; below it hides behind a "Bộ lọc" button + Drawer.
 */
export function FilterSidebar({
  facets,
  categories,
  currentCategory,
  currentSeller,
  currentMinPrice,
  currentMaxPrice,
  currentMinRating,
  currentAttrs = {},
  currentQuery,
  currentSort,
  sellerNames = {},
}: FilterSidebarProps) {
  const state: SearchState = {
    ...parseSearchParams({
      q: currentQuery,
      category: currentCategory,
      seller: currentSeller,
      sort: currentSort,
    }),
    minPrice: currentMinPrice,
    maxPrice: currentMaxPrice,
    minRating: currentMinRating,
    attrs: currentAttrs,
  };
  const hasAnyFacet =
    facets.categories.length > 0 ||
    facets.priceRanges.length > 0 ||
    facets.ratings.length > 0 ||
    facets.sellers.length > 0 ||
    facets.tags.length > 0 ||
    facets.skus.length > 0;

  return (
    <aside data-testid="search-facets" className="w-full">
      <div className="hidden lg:block">
        <Card padded>
          <FilterContent
            facets={facets}
            categories={categories}
            state={state}
            sellerNames={sellerNames}
            idPrefix="inline"
            showSubmit
          />
          {!hasAnyFacet && (
            <p className="mt-4 text-sm text-text-secondary">
              Chưa có bộ lọc nào cho kết quả này.
            </p>
          )}
        </Card>
      </div>

      <FilterDrawer
        activeCount={activeFilterCount(state)}
        formId="drawer-price-form"
      >
        <FilterContent
          facets={facets}
          categories={categories}
          state={state}
          sellerNames={sellerNames}
          idPrefix="drawer"
          showSubmit={false}
        />
      </FilterDrawer>
    </aside>
  );
}
