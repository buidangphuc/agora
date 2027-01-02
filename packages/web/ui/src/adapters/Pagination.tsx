import { components } from "@fe-platform/tokens";
import {
  Pagination as PlatformPagination,
  type PaginationProps as PlatformPaginationProps,
} from "@fe-platform/ui";
import NextLink from "next/link";

import {
  type CursorPage,
  type CursorParams,
  cursorHref,
  firstPage,
  nextPage,
  previousPage,
  readCursorPage,
} from "./cursorStack";

const { pagination } = components;

export type NumberedPaginationProps = Omit<
  PlatformPaginationProps,
  "label" | "previousLabel" | "nextLabel" | "pageLabel"
>;

export interface CursorPaginationProps {
  pathname: string;
  params: CursorParams;
  nextCursor?: string;
  prefix?: string;
  label?: string;
}

export type PaginationProps = NumberedPaginationProps | CursorPaginationProps;

const pageLabel = (page: number) => `Trang ${page}`;

function Step({
  label,
  href,
  rel,
}: { label: string; href: string | null; rel?: string }) {
  return (
    <li>
      {href === null ? (
        <span
          aria-disabled="true"
          className={`${pagination.cell} ${pagination.disabled}`}
        >
          {label}
        </span>
      ) : (
        <NextLink
          href={href}
          rel={rel}
          className={`${pagination.cell} ${pagination.idle}`}
        >
          {label}
        </NextLink>
      )}
    </li>
  );
}

function CursorPagination({
  pathname,
  params,
  nextCursor,
  prefix,
  label = "Phân trang",
}: CursorPaginationProps) {
  const here = readCursorPage(params, prefix);
  if (here.page === 1 && !nextCursor) return null;
  const to = (page: CursorPage | null) =>
    page && cursorHref(pathname, params, page, prefix);
  const previous = previousPage(here);
  return (
    <nav aria-label={label}>
      <ul className={pagination.list}>
        <Step label="Trang đầu" href={to(here.page > 1 ? firstPage() : null)} />
        <Step label="Trang trước" rel="prev" href={to(previous)} />
        <li>
          <span
            aria-current="page"
            className={`${pagination.cell} ${pagination.active}`}
          >
            {pageLabel(here.page)}
          </span>
        </li>
        <Step
          label="Trang sau"
          rel="next"
          href={to(nextCursor ? nextPage(here, nextCursor) : null)}
        />
      </ul>
    </nav>
  );
}

export function Pagination(props: PaginationProps) {
  if ("pathname" in props) return <CursorPagination {...props} />;
  return (
    <PlatformPagination
      {...props}
      label="Phân trang"
      previousLabel="Trang trước"
      nextLabel="Trang sau"
      pageLabel={pageLabel}
    />
  );
}
