import { violations } from "@fe-platform/ui/testing/axe";
import {
  act,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import type { ViewListing } from "@/lib/gateway/listings";
import type { OfferResultView } from "@/lib/gateway/listings-offers";
import { ProductTableEditor } from "./ProductTableEditor";
import { updateOffersAction } from "./offerActions";

vi.mock("./offerActions", () => ({ updateOffersAction: vi.fn() }));
const toast = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn() }));
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => toast,
}));

function listing(
  id: string,
  title: string,
  over: Partial<ViewListing> = {},
): ViewListing {
  return {
    id,
    title,
    description: "",
    price: 100,
    currency: "VND",
    status: "published",
    sellerId: "s1",
    imageKeys: [],
    categoryId: "cat-fashion",
    stock: 10,
    variants: [],
    shipFromProvince: 0,
    ...over,
  };
}

const shirt = listing("l1", "Áo", {
  variants: [
    {
      id: "v1",
      listingId: "l1",
      name: "Đỏ / L",
      sku: "",
      price: 120,
      stock: 5,
      imageUrl: "",
      options: [],
    },
  ],
});
const lamp = listing("l2", "Đèn");

function open(items: ViewListing[] = [shirt, lamp]) {
  const view = render(
    <ProductTableEditor items={items} filter={<p>Bộ lọc</p>}>
      <p>Bảng thường</p>
    </ProductTableEditor>,
  );
  fireEvent.click(screen.getByRole("button", { name: "Sửa nhanh" }));
  return view;
}

const field = (name: string) =>
  screen.getByRole(name.startsWith("Giá") ? "textbox" : "spinbutton", {
    name,
  });
const type = (name: string, value: string) =>
  fireEvent.change(field(name), { target: { value } });
const press = (name: string) =>
  fireEvent.click(screen.getByRole("button", { name }));
const rowOf = (name: string) =>
  within(field(name).closest("tr") as HTMLTableRowElement);

function answers(...results: Partial<OfferResultView>[]) {
  vi.mocked(updateOffersAction).mockResolvedValue({
    ok: true,
    results: results.map((r) => ({
      listingId: "l1",
      variantId: "",
      status: "ok",
      price: 100,
      stock: 10,
      ...r,
    })),
  });
}

beforeEach(() => {
  vi.clearAllMocks();
  answers();
});

describe("quick edit of price and stock", () => {
  it("replaces the table and the filter, and comes back", () => {
    open();
    expect(screen.queryByText("Bảng thường")).not.toBeInTheDocument();
    expect(screen.queryByText("Bộ lọc")).not.toBeInTheDocument();
    expect(field("Giá của Áo - Đỏ / L")).toHaveValue("120");
    press("Đóng");
    expect(screen.getByText("Bảng thường")).toBeInTheDocument();
    expect(screen.getByText("Bộ lọc")).toBeInTheDocument();
  });

  it("sends only the changed rows, stock as a difference", async () => {
    open();
    type("Giá của Đèn", "150");
    type("Kho của Áo - Đỏ / L", "8");
    type("Kho của Áo", "11");
    type("Kho của Áo", "10");
    expect(rowOf("Giá của Đèn").getByText("Đã sửa")).toBeInTheDocument();
    expect(rowOf("Giá của Áo").queryByText("Đã sửa")).not.toBeInTheDocument();
    fireEvent.submit(field("Giá của Đèn").closest("form") as HTMLFormElement);
    await waitFor(() => expect(updateOffersAction).toHaveBeenCalledTimes(1));
    expect(updateOffersAction).toHaveBeenCalledWith(expect.any(String), [
      { listingId: "l1", variantId: "v1", stock: { delta: 3, expected: 5 } },
      { listingId: "l2", variantId: "", price: { price: 150, expected: 100 } },
    ]);
  });

  it("keeps a refused row with its reason and the stored value", async () => {
    open();
    type("Giá của Áo", "90");
    type("Giá của Đèn", "150");
    type("Kho của Đèn", "12");
    answers(
      { status: "conflict", price: 111000 },
      { listingId: "l2", price: 150, stock: 9 },
    );
    press("Lưu thay đổi");
    expect(
      await screen.findByText("Giá đã đổi ở nơi khác, hiện là 111.000đ."),
    ).toBeInTheDocument();
    expect(field("Giá của Áo")).toHaveValue("90");
    expect(field("Giá của Đèn")).toHaveValue("150");
    expect(field("Kho của Đèn")).toHaveValue(9);
    expect(
      rowOf("Giá của Đèn").getByText("Đã lưu, kho hiện có 9"),
    ).toBeInTheDocument();
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Đã lưu 1 dòng, 1 dòng chưa lưu.",
    );
    expect(toast.error).not.toHaveBeenCalled();

    answers({ price: 90 });
    press("Lưu thay đổi");
    await waitFor(() => expect(updateOffersAction).toHaveBeenCalledTimes(2));
    const [first, second] = vi.mocked(updateOffersAction).mock.calls;
    expect(second[1]).toEqual([
      {
        listingId: "l1",
        variantId: "",
        price: { price: 90, expected: 111000 },
      },
    ]);
    expect(second[0]).not.toBe(first[0]);
  });

  it.each([
    ["stock_below_zero", "Không đủ kho để giảm, hiện còn 2."],
    ["locked", "Sản phẩm đang bị khóa hoặc tạm ẩn."],
    ["not_found", "Không còn sản phẩm hoặc phân loại này."],
    ["invalid", "Giá trị không hợp lệ."],
    ["not_applied", "Chưa lưu vì một dòng khác của sản phẩm bị từ chối."],
  ] as const)("explains the result %s on the row", async (status, text) => {
    open();
    type("Kho của Áo", "1");
    answers({ status, stock: 2 });
    press("Lưu thay đổi");
    expect(await screen.findByText(text)).toBeInTheDocument();
    expect(field("Kho của Áo")).toHaveValue(1);
  });

  it("sends the same save with the same key after a lost answer", async () => {
    open();
    type("Kho của Áo", "14");
    vi.mocked(updateOffersAction).mockRejectedValueOnce(new Error("network"));
    press("Lưu thay đổi");
    const again = await screen.findByRole("button", { name: "Gửi lại" });
    expect(field("Kho của Áo")).toBeDisabled();
    expect(
      screen.queryByRole("button", { name: "Bỏ thay đổi" }),
    ).not.toBeInTheDocument();
    answers({ stock: 14 });
    fireEvent.click(again);
    await waitFor(() => expect(field("Kho của Áo")).toBeEnabled());
    const [first, second] = vi.mocked(updateOffersAction).mock.calls;
    expect(second).toEqual(first);
    expect(field("Kho của Áo")).toHaveValue(14);
  });

  it("names a wrong value at its field and sends nothing", () => {
    open();
    for (const [name, value] of [
      ["Giá của Áo", "0"],
      ["Giá của Áo", ""],
      ["Kho của Áo", "-1"],
      ["Kho của Áo - Đỏ / L", ""],
    ]) {
      type(name, value);
      expect(field(name)).toBeInvalid();
      press("Lưu thay đổi");
      expect(updateOffersAction).not.toHaveBeenCalled();
      press("Bỏ thay đổi");
    }
    type("Giá của Áo - Đỏ / L", "0");
    expect(field("Giá của Áo - Đỏ / L")).toBeValid();
  });

  it("sends at most 50 rows", () => {
    const many = Array.from({ length: 51 }, (_, i) =>
      listing(`m${i}`, `Món ${i}`),
    );
    open(many);
    many.forEach((_, i) => type(`Giá của Món ${i}`, "5"));
    expect(
      screen.getByText("Mỗi lần lưu tối đa 50 dòng, bạn đã sửa 51."),
    ).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Lưu thay đổi" })).toBeDisabled();
  }, 20_000);

  it("locks the inputs of a banned product", () => {
    open([listing("l1", "Áo", { status: "banned" }), lamp]);
    expect(field("Giá của Áo")).toBeDisabled();
    expect(field("Kho của Áo")).toBeDisabled();
    expect(field("Giá của Đèn")).toBeEnabled();
  });

  it("asks before leaving with changes", () => {
    const confirm = vi.spyOn(window, "confirm").mockReturnValue(false);
    render(<a href="/seller/orders">Đơn hàng</a>);
    open();
    const leave = () =>
      fireEvent.click(screen.getByRole("link", { name: "Đơn hàng" }));
    const close = () => {
      const event = new Event("beforeunload", { cancelable: true });
      act(() => {
        window.dispatchEvent(event);
      });
      return event.defaultPrevented;
    };
    type("Giá của Áo", "5");
    expect(leave()).toBe(false);
    expect(confirm).toHaveBeenCalledTimes(1);
    expect(close()).toBe(true);
    press("Bỏ thay đổi");
    expect(field("Giá của Áo")).toHaveValue("100");
    leave();
    expect(confirm).toHaveBeenCalledTimes(1);
    expect(close()).toBe(false);
    confirm.mockRestore();
  });

  it("has no axe violations with a refused row", async () => {
    const { container } = open();
    type("Giá của Áo", "90");
    answers({ status: "conflict", price: 95 });
    press("Lưu thay đổi");
    await screen.findByText("Giá đã đổi ở nơi khác, hiện là 95đ.");
    expect(await violations(container)).toEqual([]);
  });
});
