import { OrderService } from "@fe-platform/contract/platform/order/v1/order_connect";
import { violations } from "@fe-platform/ui/testing/axe";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("next/navigation", () => ({
  useRouter: () => ({ refresh: vi.fn() }),
}));
vi.mock("./actions", () => ({
  moveParcelAction: vi.fn(),
  moveParcelsAction: vi.fn(),
}));

import { makeClients } from "@/lib/clients";
import { Delivery } from "./Delivery";
import { ParcelDetailView } from "./ParcelDetailView";
import { type DeliveryRow, toDeliveryRow } from "./domain/delivery";

afterEach(cleanup);

const provinces = [{ code: 79, name: "Hồ Chí Minh" }];
const answer = {
  recipientName: "Lan",
  phone: "0901234567",
  street: "12 Lê Lợi",
  wardName: "Phường Sài Gòn",
  province: 79,
  erased: false,
  items: [{ title: "Áo thun", variantName: "Đỏ, M", quantity: 2 }],
};

const parcel = {
  code: "CC1",
  direction: 1,
  orderId: "order-1",
  shopId: "shop-1",
  shopName: "shop-1",
  state: 2,
  version: 2,
  attempts: 0,
  fromProvince: "Hà Nội",
  toProvince: "Hồ Chí Minh",
  amountToCollect: 0,
  goodsValue: 100000,
  promisedAt: "31/12/2026",
  allowedMoves: [3],
};

const page = (delivery?: DeliveryRow) =>
  render(
    <ParcelDetailView
      parcel={parcel}
      delivery={<Delivery delivery={delivery} />}
      events={[]}
      canEdit
    />,
  );

describe("delivery details", () => {
  it("has a client for the orders", () => {
    expect(makeClients().order).toBeDefined();
    expect(OrderService.methods.getDeliveryDetails).toBeDefined();
  });

  it("shows the receiver and what is in the parcel", async () => {
    const view = page(toDeliveryRow(answer, provinces));
    const text = view.container.textContent;
    for (const part of [
      "Người nhận",
      "Lan",
      "0901234567",
      "12 Lê Lợi, Phường Sài Gòn, Hồ Chí Minh",
      "Hàng trong kiện",
      "Áo thun (Đỏ, M) × 2",
    ]) {
      expect(text).toContain(part);
    }
    expect(await violations(view.container)).toEqual([]);
  });

  it("says that the buyer deleted the account", () => {
    const view = page(
      toDeliveryRow(
        {
          ...answer,
          recipientName: "",
          phone: "",
          street: "",
          wardName: "",
          province: 0,
          erased: true,
        },
        provinces,
      ),
    );
    expect(view.container.textContent).toContain("Người mua đã xóa tài khoản");
    expect(view.container.textContent).toContain("Áo thun (Đỏ, M) × 2");
  });

  it("offers no retry for a refused address", () => {
    render(<Delivery problem="forbidden" />);
    expect(screen.queryByText("Không có quyền")).not.toBeNull();
    expect(screen.queryByRole("button", { name: "Thử lại" })).toBeNull();
  });

  it("keeps the parcel and its moves when the address does not load", () => {
    const view = page();
    expect(view.container.textContent).toContain("Chưa tải được địa chỉ");
    expect(view.container.textContent).toContain("Kiện CC1");
    expect(screen.getAllByRole("button").length).toBeGreaterThan(0);
  });
});
