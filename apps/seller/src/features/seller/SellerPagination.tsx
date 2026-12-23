import { Link } from "@fe-platform/ui/adapters/Link";
import { Pagination } from "@fe-platform/ui/adapters/Pagination";
import { focusRing } from "@fe-platform/ui/adapters/focus";

const compactOff =
  "inline-flex h-9 items-center rounded-lg border border-border-subtle bg-surface-card px-3 text-sm text-text-disabled opacity-50 pointer-events-none";

/**
 * Pagination for the seller tables: full page links from 768px up, and only
 * previous / current / next on a phone.
 */
export function SellerPagination(
  props:
    | {
        current: number;
        total: number;
        pageSize: number;
        hrefFor: (page: number) => string;
        mode?: "offset";
      }
    | {
        mode: "cursor";
        current: number;
        firstHref: string;
        nextHref: string | null;
      },
) {
  if (props.mode === "cursor") {
    const { current, firstHref, nextHref } = props;
    if (current <= 1 && !nextHref) return null;
    return (
      <nav
        aria-label="Phân trang"
        className="flex items-center justify-between gap-3"
      >
        {current > 1 ? (
          <Link href={firstHref} variant="outline" size="xs">
            Trang đầu
          </Link>
        ) : (
          <span />
        )}
        <span className="text-sm text-text-secondary" aria-current="page">
          Trang {current}
        </span>
        {nextHref ? (
          <Link href={nextHref} rel="next" variant="outline" size="xs">
            Trang sau
          </Link>
        ) : (
          <span />
        )}
      </nav>
    );
  }
  const { current, total, pageSize, hrefFor } = props;
  const pages = Math.max(1, Math.ceil(total / Math.max(1, pageSize)));
  if (pages <= 1) return null;
  const page = Math.min(Math.max(1, current), pages);
  return (
    <>
      <div className="hidden md:block">
        <Pagination
          current={page}
          total={total}
          pageSize={pageSize}
          hrefFor={hrefFor}
        />
      </div>
      <nav
        aria-label="Phân trang (di động)"
        className="flex items-center justify-between gap-3 md:hidden"
      >
        {page > 1 ? (
          <Link href={hrefFor(page - 1)} rel="prev" variant="outline" size="xs">
            Trước
          </Link>
        ) : (
          <span aria-disabled="true" className={compactOff}>
            Trước
          </span>
        )}
        <span className="text-sm text-text-secondary" aria-current="page">
          Trang {page}/{pages}
        </span>
        {page < pages ? (
          <Link href={hrefFor(page + 1)} rel="next" variant="outline" size="xs">
            Sau
          </Link>
        ) : (
          <span aria-disabled="true" className={compactOff}>
            Sau
          </span>
        )}
      </nav>
    </>
  );
}
