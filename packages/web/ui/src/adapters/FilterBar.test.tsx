import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { violations } from "../testing/axe";
import { FilterBar } from "./FilterBar";

const filters = [
  { id: "open", label: "Đang mở", count: 3 },
  { id: "done", label: "Đã xong" },
];

describe("FilterBar", () => {
  it("marks the chosen link and offers to clear", async () => {
    render(
      <FilterBar
        label="Trạng thái"
        filters={filters}
        current="done"
        hrefFor={(id) => `/x?status=${id}`}
        clearHref="/x"
      />,
    );
    const done = screen.getByRole("link", { name: "Đã xong" });
    expect(done).toHaveAttribute("aria-current", "true");
    expect(done).toHaveClass("bg-action-primary", "min-h-touch");
    const open = screen.getByRole("link", { name: "Đang mở (3)" });
    expect(open).not.toHaveAttribute("aria-current");
    expect(open).toHaveAttribute("href", "/x?status=open");
    expect(screen.getByRole("link", { name: "Xóa lọc" })).toHaveAttribute(
      "href",
      "/x",
    );
    expect(await violations(document.body)).toEqual([]);
  });

  it("presses the chosen button and reports a click", () => {
    const onSelect = vi.fn();
    const onClear = vi.fn();
    render(
      <FilterBar
        label="Trạng thái"
        filters={filters}
        current="open"
        onSelect={onSelect}
        onClear={onClear}
      />,
    );
    expect(screen.getByRole("button", { name: "Đang mở (3)" })).toHaveAttribute(
      "aria-pressed",
      "true",
    );
    const done = screen.getByRole("button", { name: "Đã xong" });
    expect(done).toHaveAttribute("aria-pressed", "false");
    fireEvent.click(done);
    expect(onSelect).toHaveBeenCalledWith("done");
    fireEvent.click(screen.getByRole("button", { name: "Xóa lọc" }));
    expect(onClear).toHaveBeenCalled();
  });

  it("offers no clearing when nothing can be cleared", () => {
    render(
      <FilterBar
        label="Trạng thái"
        filters={filters}
        current="open"
        hrefFor={(id) => `/x?status=${id}`}
      />,
    );
    expect(screen.queryByText("Xóa lọc")).toBeNull();
  });
});
