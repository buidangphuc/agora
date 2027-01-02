import { render, screen, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { setupUser } from "@/test/user";

import { OrderSummary } from "./OrderSummary";

const action = <button type="button">Đi tiếp</button>;

describe("OrderSummary", () => {
  it("Checkout coherence: the frontend adds nothing up: shows the server total unchanged even when it differs from subtotal - discount + shipping", () => {
    render(
      <OrderSummary
        itemCount={2}
        subtotal={300000}
        discount={30000}
        total={999000}
        voucherCode="SAVE10"
        shipping={{ fee: 20000, isFree: false }}
        action={action}
      />,
    );
    const card = screen.getByTestId("order-summary");
    expect(within(card).getByText("300.000đ")).toBeInTheDocument();
    expect(within(card).getByTestId("voucher-discount")).toHaveTextContent(
      "-30.000đ",
    );
    expect(within(card).getByText("20.000đ")).toBeInTheDocument();
    expect(within(card).getByTestId("order-total")).toHaveTextContent(
      "999.000",
    );
    expect(within(card).queryByText("290.000đ")).toBeNull();
  });

  it("lists xu before the rest to pay and the rows add up", () => {
    const { rerender } = render(
      <OrderSummary
        itemCount={2}
        subtotal={300000}
        bundleDiscount={0}
        discount={30000}
        xu={100000}
        total={190000}
        shipping={{ fee: 20000, isFree: false }}
        action={action}
      />,
    );
    const card = screen.getByTestId("order-summary");
    const labels = within(card)
      .getAllByRole("term")
      .map((t) => t.textContent);
    expect(labels).toEqual([
      "Tạm tính (2 sản phẩm)",
      "Giảm giá",
      "Phí vận chuyển",
      "Xu",
      "Còn phải trả",
    ]);
    const amounts = within(card)
      .getAllByRole("definition")
      .map((d) => {
        const text = d.textContent ?? "";
        const value = Number(text.replace(/\D/g, ""));
        return text.trim().startsWith("-") ? -value : value;
      });
    const rest = amounts.pop();
    expect(amounts.reduce((a, b) => a + b, 0)).toBe(rest);
    rerender(
      <OrderSummary
        itemCount={2}
        subtotal={300000}
        discount={0}
        total={300000}
        shipping={null}
        action={action}
      />,
    );
    expect(within(card).queryByText("Xu")).toBeNull();
    expect(within(card).getByText("Tổng cộng")).toBeInTheDocument();
  });

  it("always renders the discount row ('-' when none) and a Freeship tag", () => {
    render(
      <OrderSummary
        itemCount={1}
        subtotal={600000}
        discount={0}
        total={600000}
        shipping={{ fee: 0, isFree: true }}
        action={action}
      />,
    );
    const card = screen.getByTestId("order-summary");
    expect(within(card).getByTestId("voucher-discount")).toHaveTextContent("-");
    expect(within(card).getByText("Freeship")).toBeInTheDocument();
    expect(within(card).getByTestId("order-total")).toHaveTextContent(
      "600.000",
    );
  });

  it("shows the fee as pending when no address is chosen yet", () => {
    render(
      <OrderSummary
        itemCount={1}
        subtotal={100000}
        discount={0}
        total={100000}
        shipping={null}
        action={action}
      />,
    );
    expect(screen.getByText("Tính ở bước thanh toán")).toBeInTheDocument();
  });

  it("mobile: sticky bottom bar with the total opens a Drawer with the breakdown", async () => {
    const user = setupUser();
    render(
      <OrderSummary
        itemCount={1}
        subtotal={100000}
        discount={0}
        total={777000}
        shipping={{ fee: 35000, isFree: false }}
        action={action}
        mobileAction={<button type="button">Tiếp tục</button>}
      />,
    );
    const bar = screen.getByTestId("mobile-summary-bar");
    expect(bar.className).toContain("lg:hidden");
    expect(bar.className).toContain("fixed");
    expect(bar.className).toContain("z-bar");
    expect(within(bar).getByText("777.000đ")).toBeInTheDocument();
    expect(within(bar).getByRole("button", { name: "Tiếp tục" })).toBeVisible();
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();

    await user.click(within(bar).getByRole("button", { name: "Chi tiết" }));
    const drawer = screen.getByRole("dialog");
    expect(within(drawer).getByText("35.000đ")).toBeInTheDocument();
    expect(within(drawer).getByText(/Tạm tính/)).toBeInTheDocument();
  });

  it("hides the desktop card below lg (no horizontal overflow source) and keeps it sticky from lg", () => {
    render(
      <OrderSummary
        itemCount={1}
        subtotal={1}
        discount={0}
        total={1}
        shipping={null}
        action={action}
      />,
    );
    const card = screen.getByTestId("order-summary")
      .parentElement as HTMLElement;
    expect(card.className).toContain("hidden");
    expect(card.className).toContain("lg:sticky");
    expect(card.className).toContain("lg:block");
  });

  it("keeps the discount label identical with and without a voucher (no layout shift)", () => {
    const props = {
      itemCount: 1,
      subtotal: 100000,
      total: 100000,
      shipping: { fee: 0, isFree: true },
      action,
    };
    const { rerender } = render(<OrderSummary {...props} discount={0} />);
    const dtText = () =>
      within(screen.getByTestId("order-summary"))
        .getAllByText("Giảm giá")
        .map((el) => el.closest("dt")?.textContent);
    expect(dtText()).toEqual(["Giảm giá"]);
    rerender(<OrderSummary {...props} discount={10000} voucherCode="SAVE10" />);
    const card = screen.getByTestId("order-summary");
    // chip lives in the value (fixed-height line), never in the wrapping label
    expect(dtText()).toEqual(["Giảm giá"]);
    expect(within(card).getByText("SAVE10").closest("dt")).toBeNull();
    expect(within(card).getByTestId("voucher-discount")).toHaveTextContent(
      "-10.000đ",
    );
  });
});
