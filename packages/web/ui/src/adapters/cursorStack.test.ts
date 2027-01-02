import { describe, expect, it } from "vitest";

import {
  CURSOR_STACK_LIMIT,
  type CursorPage,
  cursorHref,
  firstPage,
  nextPage,
  previousPage,
  readCursorPage,
} from "./cursorStack";

const forward = (times: number, limit?: number): CursorPage => {
  let page = firstPage();
  for (let i = 1; i <= times; i++) page = nextPage(page, `c${i}`, limit);
  return page;
};

const read = (href: string) =>
  readCursorPage(new URLSearchParams(href.split("?")[1] ?? ""));

describe("cursorStack", () => {
  it("the way back follows the stack of cursors", () => {
    const third = forward(2);
    expect(third).toEqual({ cursor: "c2", back: ["c1"], page: 3 });
    const href = cursorHref("/admin/orders", { status: "open" }, third);
    expect(href).toBe("/admin/orders?status=open&cursor=c2&back=c1&page=3");
    expect(read(href)).toEqual(third);

    const second = previousPage(third);
    expect(second).toEqual({ cursor: "c1", back: [], page: 2 });
    expect(previousPage(second as CursorPage)).toEqual(firstPage());
    expect(previousPage(firstPage())).toBeNull();
    expect(
      cursorHref("/admin/orders", new URLSearchParams(href), firstPage()),
    ).not.toContain("cursor=");
  });

  it("drops the oldest cursor at the limit", () => {
    const far = forward(CURSOR_STACK_LIMIT + 3);
    expect(far.back).toHaveLength(CURSOR_STACK_LIMIT);
    expect(far.back[0]).toBe("c3");
    expect(far.page).toBe(CURSOR_STACK_LIMIT + 4);

    let page = forward(3, 1);
    expect(page).toEqual({ cursor: "c3", back: ["c2"], page: 4 });
    page = previousPage(page) as CursorPage;
    expect(page).toEqual({ cursor: "c2", back: [], page: 3 });
    expect(previousPage(page)).toBeNull();
    expect(cursorHref("/list", {}, firstPage())).toBe("/list");
  });

  it("reads a broken address as the first page or a plain page", () => {
    expect(readCursorPage({})).toEqual(firstPage());
    expect(readCursorPage({ page: "9", back: ["x"] })).toEqual(firstPage());
    expect(readCursorPage({ cursor: "c", page: "-3" })).toEqual({
      cursor: "c",
      back: [],
      page: 2,
    });
    expect(
      readCursorPage({ cursor: "c", page: "1e21", back: ["b"] }).page,
    ).toBe(3);
    expect(
      readCursorPage({
        cursor: "c",
        page: "99",
        back: Array.from({ length: 40 }, (_, i) => `b${i}`),
      }).back,
    ).toHaveLength(CURSOR_STACK_LIMIT);
  });
});
