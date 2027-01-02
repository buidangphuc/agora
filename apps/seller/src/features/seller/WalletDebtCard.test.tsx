import { SellerDebtCause } from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { violations } from "@fe-platform/ui/testing/axe";
import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { WalletDebtCard } from "./WalletDebtCard";

const NEXT =
  "Tiền bán hàng tiếp theo sẽ bù vào khoản này. Nếu muốn trả ngay, hãy liên hệ Agora.";
const debt = {
  cause: SellerDebtCause.REFUND,
  orderId: "ord12345-3456",
  since: "3/1/2027",
};
const card = () => screen.getByTestId("wallet-debt");

describe("WalletDebtCard", () => {
  it("names the debt, its day, its cause and its order", async () => {
    render(<WalletDebtCard balance={-199000} debt={debt} />);
    expect(card()).toHaveTextContent("Đang nợ 199.000đ từ 3/1/2027");
    expect(card()).toHaveTextContent("Lý do: khoản hoàn cho người mua.");
    expect(card()).toHaveTextContent(NEXT);
    expect(screen.getByRole("link", { name: "Đơn #ord12345" })).toHaveAttribute(
      "href",
      "/seller/orders/ord12345-3456",
    );
    expect(await violations(document.body)).toEqual([]);
  });

  it("names a correction without an order and without a link", () => {
    render(
      <WalletDebtCard
        balance={-5000}
        debt={{ ...debt, cause: SellerDebtCause.CORRECTION, orderId: "" }}
      />,
    );
    expect(card()).toHaveTextContent("Lý do: Agora sửa một bút toán sai.");
    expect(screen.queryByRole("link")).toBeNull();
  });

  it("keeps the amount when the cause is missing", async () => {
    const { unmount } = render(
      <WalletDebtCard balance={-199000} debt={null} />,
    );
    expect(card()).toHaveTextContent("Đang nợ 199.000đ");
    expect(card()).not.toHaveTextContent("199.000đ từ");
    expect(card()).toHaveTextContent("Chưa tải được lý do.");
    expect(await violations(document.body)).toEqual([]);
    unmount();
    render(
      <WalletDebtCard
        balance={-199000}
        debt={{ ...debt, cause: 99 as SellerDebtCause, orderId: "" }}
      />,
    );
    expect(card()).toHaveTextContent("Lý do: chưa rõ lý do.");
    expect(screen.queryByRole("link")).toBeNull();
  });

  it.each([0, 5000])("draws nothing for a balance of %s", (balance) => {
    const { container } = render(
      <WalletDebtCard balance={balance} debt={debt} />,
    );
    expect(container).toBeEmptyDOMElement();
  });
});
