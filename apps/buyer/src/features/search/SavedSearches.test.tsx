import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

const save = vi.hoisted(() => vi.fn());
const del = vi.hoisted(() => vi.fn());
const toast = vi.hoisted(() => ({
  success: vi.fn(),
  error: vi.fn(),
  info: vi.fn(),
  showToast: vi.fn(),
}));

vi.mock("./actions", () => ({
  saveSearchAction: save,
  deleteSavedSearchAction: del,
}));
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => toast,
}));

import { SavedSearches } from "./SavedSearches";

beforeEach(() => vi.clearAllMocks());

describe("SavedSearches", () => {
  it("disables saving without a keyword", () => {
    render(<SavedSearches currentQuery="" initialSaved={[]} />);
    expect(
      screen.getByRole("button", { name: /Lưu tìm kiếm này/ }),
    ).toBeDisabled();
    expect(
      screen.getByText("Chưa có tìm kiếm nào được lưu."),
    ).toBeInTheDocument();
  });

  it("shows pending, then a success toast and the saved item", async () => {
    const gate: { resolve: (v: unknown) => void } = { resolve: () => {} };
    save.mockReturnValue(
      new Promise((resolve) => {
        gate.resolve = resolve;
      }),
    );
    render(<SavedSearches currentQuery="ao" initialSaved={[]} />);
    const button = screen.getByRole("button", { name: /Lưu tìm kiếm này/ });
    fireEvent.click(button);
    await waitFor(() => expect(button).toHaveAttribute("aria-busy", "true"));
    expect(button).toBeDisabled();
    gate.resolve({
      ok: true,
      data: { id: "1", query: "ao", filtersJson: "", createdAt: "" },
    });
    await waitFor(() =>
      expect(toast.success).toHaveBeenCalledWith("Đã lưu tìm kiếm."),
    );
    expect(screen.getByRole("link", { name: "ao" })).toBeInTheDocument();
    expect(button).not.toBeDisabled();
  });

  it("shows an error toast with the action error and re-enables the button", async () => {
    save.mockResolvedValue({ ok: false, error: "Lưu thất bại" });
    render(<SavedSearches currentQuery="ao" initialSaved={[]} />);
    const button = screen.getByRole("button", { name: /Lưu tìm kiếm này/ });
    fireEvent.click(button);
    await waitFor(() =>
      expect(screen.getByText("Lưu thất bại")).toBeInTheDocument(),
    );
    expect(button).not.toBeDisabled();
    expect(screen.queryByRole("link", { name: "ao" })).toBeNull();
  });

  it("restores a removed item when the delete fails", async () => {
    del.mockResolvedValue({ ok: false, error: "x" });
    render(
      <SavedSearches
        currentQuery=""
        initialSaved={[
          { id: "1", query: "ao", filtersJson: "", createdAt: "" },
        ]}
      />,
    );
    fireEvent.click(screen.getByRole("button", { name: "Xóa tìm kiếm ao" }));
    await waitFor(() => expect(screen.getByRole("alert")).toBeInTheDocument());
    expect(screen.getByRole("link", { name: "ao" })).toBeInTheDocument();
  });

  it("saves the filters and links the saved row with them", async () => {
    const filtersJson = '{"brand_code":"SAMSUNG","min_price":"1000"}';
    save.mockResolvedValue({
      ok: true,
      data: { id: "1", query: "ao", filtersJson, createdAt: "" },
    });
    render(
      <SavedSearches
        currentQuery="ao"
        currentFiltersJson={filtersJson}
        initialSaved={[]}
      />,
    );
    fireEvent.click(screen.getByRole("button", { name: /Lưu tìm kiếm này/ }));
    const link = await screen.findByRole("link", {
      name: "ao · SAMSUNG · Từ 1.000đ",
    });
    expect(save).toHaveBeenCalledWith("ao", filtersJson);
    expect(link).toHaveAttribute(
      "href",
      "/search?q=ao&brand=SAMSUNG&minPrice=1000",
    );
  });

  it("tells apart the rows and delete buttons of one keyword by their filters", () => {
    const row = (id: string, filtersJson: string) => ({
      id,
      query: "ao",
      filtersJson,
      createdAt: "",
    });
    render(
      <SavedSearches
        currentQuery=""
        categoryNames={{ c1: "Thời trang" }}
        brandNames={{ SAMSUNG: "Samsung" }}
        initialSaved={[
          row("1", ""),
          row("2", '{"category_id":"c1","brand_code":"SAMSUNG"}'),
          row(
            "3",
            '{"min_price":"1000","max_price":"2000","min_rating":"4","sku.color":"do"}',
          ),
          row("4", '{"seller_id":"s1"}'),
          row("5", '{"seller_id":"s2"}'),
        ]}
      />,
    );
    const names = [
      "ao",
      "ao · Thời trang · Samsung",
      "ao · 1.000đ - 2.000đ · Từ 4 sao · Đỏ",
      "ao · Một shop",
      "ao · Một shop (2)",
    ];
    for (const name of names) {
      expect(screen.getByRole("link", { name })).toBeInTheDocument();
      expect(
        screen.getByRole("button", { name: `Xóa tìm kiếm ${name}` }),
      ).toBeInTheDocument();
    }
  });
});
