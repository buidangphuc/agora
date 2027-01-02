import { ShopSuspensionReason } from "@fe-platform/contract/platform/shop/v1/shop_pb";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { ToastProvider } from "@fe-platform/ui/adapters/ToastProvider";

import type { ShopRow } from "@/lib/gateway/shops";

import { ShopsView } from "./ShopsView";
import { setShopSuspensionAction } from "./actions";

vi.mock("./actions", () => ({ setShopSuspensionAction: vi.fn() }));

const row = (status: ShopRow["status"]): ShopRow => ({
  shopId: "s-1",
  ownerId: "u-1",
  name: "Shop An",
  slug: "shop-an",
  province: 1,
  status,
  suspendReason: "",
});

const view = (status: ShopRow["status"], canSuspend = true) => (
  <ToastProvider>
    <ShopsView
      rows={[row(status)]}
      provinces={{ 1: "Hà Nội" }}
      nextCursor=""
      filters={{ query: "", ownerId: "", status: "", cursor: "" }}
      canSuspend={canSuspend}
    />
  </ToastProvider>
);

const confirm = (name: string) =>
  fireEvent.click(
    within(screen.getByRole("dialog")).getByRole("button", { name }),
  );

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(setShopSuspensionAction).mockResolvedValue({
    ok: true,
    message: "Đã cập nhật.",
  });
});
afterEach(cleanup);

describe("the list of the shops", () => {
  it("names the address of a shop in Vietnamese", () => {
    render(view("active"));
    expect(
      screen.getByRole("columnheader", { name: "Đường dẫn" }),
    ).toBeInTheDocument();
    expect(screen.getByLabelText("Tên hoặc đường dẫn")).toBeInTheDocument();
    expect(document.body.textContent).not.toMatch(/slug/i);
  });

  const pickReason = (note: string) => {
    fireEvent.change(screen.getByLabelText(/Lý do/), {
      target: { value: String(ShopSuspensionReason.OTHER) },
    });
    fireEvent.change(screen.getByLabelText(/Ghi chú/), {
      target: { value: note },
    });
  };

  it("asks for a reason before it suspends", async () => {
    const page = render(view("active"));
    fireEvent.click(screen.getByRole("button", { name: "Tạm dừng" }));
    confirm("Tạm dừng");
    expect(setShopSuspensionAction).not.toHaveBeenCalled();

    pickReason("hàng giả");
    confirm("Tạm dừng");
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(setShopSuspensionAction).toHaveBeenCalledTimes(1);
    expect(setShopSuspensionAction).toHaveBeenLastCalledWith(
      "s-1",
      true,
      ShopSuspensionReason.OTHER,
      "hàng giả",
    );

    page.rerender(view("suspended"));
    fireEvent.click(screen.getByRole("button", { name: "Bỏ tạm dừng" }));
    confirm("Bỏ tạm dừng");
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(setShopSuspensionAction).toHaveBeenCalledTimes(2);
    expect(setShopSuspensionAction).toHaveBeenLastCalledWith(
      "s-1",
      false,
      0,
      "",
    );
  });

  it("keeps the dialog with the reason when nothing changed", async () => {
    vi.mocked(setShopSuspensionAction).mockResolvedValue({
      ok: false,
      error: "Cửa hàng không thay đổi.",
    });
    render(view("active"));
    fireEvent.click(screen.getByRole("button", { name: "Tạm dừng" }));
    pickReason("x");
    confirm("Tạm dừng");
    expect(
      await screen.findByText("Cửa hàng không thay đổi."),
    ).toBeInTheDocument();
    expect(screen.getByLabelText(/Ghi chú/)).toHaveValue("x");
  });

  it("draws no button without shop.suspend", () => {
    render(view("active", false));
    expect(screen.queryByRole("button", { name: "Tạm dừng" })).toBeNull();
  });
});
