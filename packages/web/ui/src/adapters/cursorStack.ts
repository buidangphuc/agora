export const CURSOR_STACK_LIMIT = 10;

export interface CursorPage {
  cursor: string;
  back: string[];
  page: number;
}

export type CursorParams =
  | URLSearchParams
  | Record<string, string | string[] | undefined>;

const KEYS = ["cursor", "back", "page"];

function toSearch(params: CursorParams): URLSearchParams {
  if (params instanceof URLSearchParams) return new URLSearchParams(params);
  const search = new URLSearchParams();
  for (const [key, value] of Object.entries(params)) {
    for (const one of [value].flat()) {
      if (one !== undefined) search.append(key, one);
    }
  }
  return search;
}

export function firstPage(): CursorPage {
  return { cursor: "", back: [], page: 1 };
}

export function readCursorPage(params: CursorParams): CursorPage {
  const search = toSearch(params);
  const cursor = search.get("cursor") ?? "";
  if (!cursor) return firstPage();
  const back = search.getAll("back").filter(Boolean);
  const page = Number(search.get("page"));
  return {
    cursor,
    back: back.slice(-CURSOR_STACK_LIMIT),
    page: Math.max(Number.isSafeInteger(page) ? page : 2, back.length + 2),
  };
}

export function nextPage(
  from: CursorPage,
  cursor: string,
  limit = CURSOR_STACK_LIMIT,
): CursorPage {
  const back = from.cursor ? [...from.back, from.cursor] : [];
  return { cursor, back: back.slice(-limit), page: from.page + 1 };
}

export function previousPage(from: CursorPage): CursorPage | null {
  if (from.page <= 1) return null;
  if (from.page === 2) return firstPage();
  const cursor = from.back.at(-1);
  if (!cursor) return null;
  return { cursor, back: from.back.slice(0, -1), page: from.page - 1 };
}

export function cursorHref(
  pathname: string,
  params: CursorParams,
  to: CursorPage,
): string {
  const search = toSearch(params);
  for (const key of KEYS) search.delete(key);
  if (to.cursor) {
    search.set("cursor", to.cursor);
    for (const cursor of to.back) search.append("back", cursor);
    search.set("page", String(to.page));
  }
  const query = search.toString();
  return query ? `${pathname}?${query}` : pathname;
}
