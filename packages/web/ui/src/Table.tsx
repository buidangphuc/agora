import { components } from "@fe-platform/tokens";
import type { ReactNode } from "react";
import { Button } from "./Button";
import { cx } from "./cx";

const { table } = components;

export type TableColumn<T = Record<string, ReactNode>> = {
  key: string;
  header: string;
  render?: (row: T, index: number) => ReactNode;
  align?: keyof typeof table.align;
  sticky?: boolean;
  hideBelow?: keyof typeof table.hideBelow;
  action?: boolean;
};

export type TableProps<T = Record<string, ReactNode>> = {
  caption: string;
  captionHidden?: boolean;
  columns: TableColumn<T>[];
  rows: T[];
  rowKey?: (row: T, index: number) => string;
  rowTestId?: (row: T, index: number) => string;
  emptyText?: string;
  loading?: boolean;
  loadingRows?: number;
  error?: string;
  onRetry?: () => void;
  retryLabel?: string;
  stack?: boolean;
};

function cellClass<T>(base: string, c: TableColumn<T>, stack: boolean) {
  return cx(
    base,
    table.align[c.align ?? "left"],
    c.sticky && table.sticky,
    c.action && table.pinned,
    !stack && c.hideBelow && table.hideBelow[c.hideBelow],
  );
}

function defaultKey(row: unknown, index: number) {
  const id = (row as { id?: unknown } | null)?.id;
  return id === undefined || id === null ? String(index) : String(id);
}

/** Read-only data table with a required caption, column-scoped headers, row keys, custom cells and empty, loading and error states. */
export function Table<T = Record<string, ReactNode>>({
  caption,
  captionHidden,
  columns,
  rows,
  rowKey = defaultKey,
  rowTestId,
  emptyText = "Nothing to show yet.",
  loading = false,
  loadingRows = 5,
  error,
  onRetry,
  retryLabel = "Try again",
  stack = false,
}: TableProps<T>) {
  const role = (name: string) => (stack ? { role: name } : {});
  const message = stack ? table.stack.message : undefined;
  const stackCell = (c: TableColumn<T>) =>
    stack && (c.action ? table.stack.action : table.stack.cell);

  let body: ReactNode;
  if (error) {
    body = (
      <tr {...role("row")} className={message}>
        <td
          {...role("cell")}
          colSpan={columns.length}
          className={cx(table.td, message)}
        >
          <div role="alert" className={table.error}>
            <p>{error}</p>
            {onRetry && (
              <Button variant="secondary" size="sm" onClick={onRetry}>
                {retryLabel}
              </Button>
            )}
          </div>
        </td>
      </tr>
    );
  } else if (loading) {
    body = Array.from({ length: loadingRows }, (_, i) => i).map((slot) => (
      <tr
        key={slot}
        {...role("row")}
        className={stack ? table.stack.row : undefined}
      >
        {columns.map((c) => (
          <td
            key={c.key}
            {...role("cell")}
            className={cx(cellClass(table.td, c, stack), stackCell(c))}
          >
            <span aria-hidden="true" className={table.skeleton} />
          </td>
        ))}
      </tr>
    ));
  } else if (rows.length === 0) {
    body = (
      <tr {...role("row")} className={message}>
        <td
          {...role("cell")}
          colSpan={columns.length}
          className={cx(table.empty, message)}
        >
          {emptyText}
        </td>
      </tr>
    );
  } else {
    body = rows.map((row, i) => (
      <tr
        key={rowKey(row, i)}
        {...role("row")}
        data-testid={rowTestId?.(row, i)}
        className={cx(table.row, stack && table.stack.row)}
      >
        {columns.map((c) => {
          const content = c.render
            ? c.render(row, i)
            : (row as Record<string, ReactNode>)[c.key];
          const empty =
            content === null ||
            content === undefined ||
            content === false ||
            content === "";
          return (
            <td
              key={c.key}
              {...role("cell")}
              className={cx(
                cellClass(table.td, c, stack),
                stack && empty ? table.stack.empty : stackCell(c),
              )}
            >
              {stack && !c.action ? (
                <>
                  <span className={table.stack.label}>{c.header}</span>
                  <span className={table.stack.value}>{content}</span>
                </>
              ) : (
                content
              )}
            </td>
          );
        })}
      </tr>
    ));
  }

  return (
    <div className={table.wrap}>
      <table
        {...role("table")}
        className={cx(table.root, stack && table.stack.root)}
        aria-busy={loading ? true : undefined}
      >
        <caption className={captionHidden ? "sr-only" : table.caption}>
          {caption}
        </caption>
        <thead
          {...role("rowgroup")}
          className={stack ? table.stack.head : undefined}
        >
          <tr {...role("row")}>
            {columns.map((c) => (
              <th
                key={c.key}
                {...role("columnheader")}
                scope="col"
                className={cellClass(table.th, c, stack)}
              >
                {c.header}
              </th>
            ))}
          </tr>
        </thead>
        <tbody
          {...role("rowgroup")}
          className={stack ? table.stack.body : undefined}
        >
          {body}
        </tbody>
      </table>
    </div>
  );
}
