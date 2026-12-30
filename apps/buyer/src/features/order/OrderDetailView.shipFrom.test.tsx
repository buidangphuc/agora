import { OrderStatus } from "@fe-platform/contract/platform/order/v1/order_pb";
import { render, screen } from "@testing-library/react";
import React from "react";
import { describe, expect, it, vi } from "vitest";
import { OrderDetailView } from "./OrderDetailView";
import { ReturnStateProvider } from "./ReturnState";
import { makeOrder } from "./domain/orderFixtures";

vi.mock("next/navigation", () => ({ useRouter: () => ({ push: vi.fn() }) }));
vi.mock("./actions", () => ({
  reorderAction: vi.fn(),
  cancelOrderAction: vi.fn(),
  createReturnRequestAction: vi.fn(),
  confirmReceiptAction: vi.fn(),
}));
vi.mock("@/features/review/ReviewModal", () => ({ ReviewModal: () => null }));
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => ({ success: vi.fn(), error: vi.fn(), info: vi.fn() }),
}));

const origin = {
  shipFromName: "Hà Nội",
  estimatedDeliveryAt: "2026-10-18T18:00:00.000Z",
};

function view(order: ReturnType<typeof makeOrder>) {
  return render(
    <ReturnStateProvider>
      <OrderDetailView order={order} timeline={null} />
    </ReturnStateProvider>,
  );
}

const shown = (label: string) =>
  screen.getByText(label).parentElement as HTMLElement;

describe("Shipping origin: the buyer order page", () => {
  it("shows the sending province and the promised day", () => {
    view(makeOrder("order-1234-abcd", OrderStatus.PAID, origin));
    expect(shown("Gửi từ")).toHaveTextContent("Hà Nội");
    expect(shown("Dự kiến giao")).toHaveTextContent("19/10/2026");
  });

  it("leaves out what is missing or no longer promised", () => {
    const older = view(
      makeOrder("order-1234-abcd", OrderStatus.PAID, {
        shipFromName: "",
        estimatedDeliveryAt: "",
      }),
    );
    expect(screen.queryByText("Gửi từ")).toBeNull();
    expect(screen.queryByText("Dự kiến giao")).toBeNull();
    older.unmount();

    view(makeOrder("order-1234-abcd", OrderStatus.CANCELLED, origin));
    expect(shown("Gửi từ")).toHaveTextContent("Hà Nội");
    expect(screen.queryByText("Dự kiến giao")).toBeNull();
  });
});
