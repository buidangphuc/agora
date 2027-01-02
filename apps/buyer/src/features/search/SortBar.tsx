import { Link } from "@fe-platform/ui/adapters/Link";
import { SortSelect } from "./SortSelect";
import { type SearchState, type SortKey, buildSearchHref } from "./domain/url";

const TAB_SORTS: { id: SortKey; label: string }[] = [
  { id: "relevance", label: "Liên quan" },
  { id: "newest", label: "Mới nhất" },
  { id: "best_selling", label: "Bán chạy" },
];

const PRICE_SORTS: { id: SortKey; label: string }[] = [
  { id: "price_asc", label: "Giá thấp đến cao" },
  { id: "price_desc", label: "Giá cao đến thấp" },
];

/**
 * Sort controls. Desktop: link `Tabs` (Liên quan, Mới nhất, Bán chạy) plus a price
 * `Select`; mobile: one `Select` with all five. Only sorts the server honours
 * are offered.
 */
export function SortBar({
  currentSort = "relevance",
  totalResults = 0,
  state,
}: {
  currentSort?: string;
  totalResults?: number;
  /** Current URL state, so sort links keep the other params (additive). */
  state?: SearchState;
}) {
  const base: SearchState = state ?? {
    q: "",
    category: "",
    seller: "",
    brand: "",
    sort: "relevance",
    attrs: {},
    page: 1,
  };
  const hrefs = Object.fromEntries(
    [...TAB_SORTS, ...PRICE_SORTS].map((s) => [
      s.id,
      buildSearchHref(base, { sort: s.id }),
    ]),
  );
  const active = (
    [...TAB_SORTS, ...PRICE_SORTS].some((s) => s.id === currentSort)
      ? currentSort
      : "relevance"
  ) as SortKey;
  const priceActive = PRICE_SORTS.some((s) => s.id === active);

  return (
    <div className="flex flex-col gap-4 rounded-2xl border border-border-subtle bg-surface-card p-4 shadow-card sm:flex-row sm:items-center sm:justify-between sm:px-6">
      <div className="flex min-w-0 flex-wrap items-center gap-3">
        <span className="hidden text-sm font-medium text-text-secondary sm:inline">
          Sắp xếp theo
        </span>

        <div className="hidden flex-wrap items-center gap-2 sm:flex">
          <nav aria-label="Kiểu sắp xếp" className="flex items-center gap-2">
            {TAB_SORTS.map((s) => {
              const isActive = !priceActive && s.id === active;
              return (
                <Link
                  key={s.id}
                  href={hrefs[s.id] ?? "/search"}
                  variant={isActive ? "primary" : "ghost"}
                  size="sm"
                  aria-current={isActive ? "page" : undefined}
                >
                  {s.label}
                </Link>
              );
            })}
          </nav>
          <SortSelect
            label="Sắp xếp theo giá"
            placeholder="Giá"
            className="w-44"
            value={priceActive ? active : ""}
            hrefs={hrefs}
            options={PRICE_SORTS.map((s) => ({ value: s.id, label: s.label }))}
          />
        </div>

        <SortSelect
          label="Sắp xếp"
          className="w-full sm:hidden"
          value={active}
          hrefs={hrefs}
          options={[...TAB_SORTS, ...PRICE_SORTS].map((s) => ({
            value: s.id,
            label: s.label,
          }))}
        />
      </div>

      <p className="shrink-0 text-sm text-text-secondary">
        Tìm thấy{" "}
        <strong className="font-semibold text-action-primary">
          {totalResults}
        </strong>{" "}
        kết quả
      </p>
    </div>
  );
}
