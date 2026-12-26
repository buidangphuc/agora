import { proto3 } from "@bufbuild/protobuf";
import {
  SagaStepKind,
  SagaStepStatus,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import { render, screen } from "@testing-library/react";
import React from "react";
import { describe, expect, it, vi } from "vitest";

import {
  type ViewShipment,
  getSagaState,
  getShipmentTracking,
} from "@/lib/gateway/orders";
import { ShipmentStatus } from "@fe-platform/contract/platform/order/v1/order_pb";

import { OrderTimeline } from "./OrderTimeline";
import { OrderTimelineSection } from "./OrderTimelineSection";

vi.mock("next/navigation", () => ({
  useRouter: () => ({ push: vi.fn() }),
}));
vi.mock("@/lib/gateway/orders", () => ({
  getSagaState: vi.fn(),
  getShipmentTracking: vi.fn(),
}));
vi.mock("./actions", () => ({
  reorderAction: vi.fn(),
  cancelOrderAction: vi.fn(),
}));

const shipmentWithCheckpoints: ViewShipment = {
  id: "s1",
  carrier: "GHN",
  trackingCode: "TRK123",
  status: ShipmentStatus.IN_TRANSIT,
  statusText: "Đang vận chuyển",
  checkpoints: [
    {
      timestamp: "01/09 10:00",
      location: "Hà Nội",
      description: "Đã lấy hàng",
    },
    { timestamp: "02/09 08:00", location: "Đà Nẵng", description: "Đang giao" },
  ],
};

describe("OrderTimeline", () => {
  it("renders carrier checkpoints when a shipment has them", () => {
    render(<OrderTimeline shipment={shipmentWithCheckpoints} sagaSteps={[]} />);
    expect(screen.getAllByTestId("timeline-checkpoint")).toHaveLength(2);
    expect(screen.getByText("Đã lấy hàng")).toBeInTheDocument();
    expect(screen.getByText(/TRK123/)).toBeInTheDocument();
  });

  it("falls back to saga steps when there are no checkpoints", () => {
    render(
      <OrderTimeline
        shipment={null}
        sagaSteps={[
          {
            kind: SagaStepKind.STOCK_RESERVED,
            status: SagaStepStatus.SUCCESS,
            detail: "ok",
            timestamp: "01/09",
          },
        ]}
      />,
    );
    expect(screen.getByTestId("timeline-saga")).toBeInTheDocument();
    expect(screen.getByText("2. Giữ tồn kho")).toBeInTheDocument();
    expect(screen.queryByTestId("timeline-checkpoint")).toBeNull();
  });

  it("shows an empty state when there is neither shipment nor saga", () => {
    render(<OrderTimeline shipment={null} sagaSteps={[]} />);
    expect(screen.getByTestId("timeline-empty")).toBeInTheDocument();
  });

  it("lists checkpoints newest first and marks the newest as current", () => {
    render(<OrderTimeline shipment={shipmentWithCheckpoints} sagaSteps={[]} />);
    const items = screen.getAllByTestId("timeline-checkpoint");
    expect(items[0]).toHaveTextContent("Đang giao");
    expect(items[0]).toHaveAttribute("aria-current", "step");
    expect(items[1]).toHaveTextContent("Đã lấy hàng");
    expect(items[1]).not.toHaveAttribute("aria-current");
    expect(screen.getByText("GHN", { exact: false })).toBeInTheDocument();
    expect(screen.getByText("Đang vận chuyển")).toBeInTheDocument();
  });

  it("surfaces a failed saga as the failure checkpoint with a recovery action", () => {
    render(
      <OrderTimeline
        orderId="o1"
        shipment={null}
        sagaSteps={[
          {
            kind: SagaStepKind.ORDER_CREATED,
            status: SagaStepStatus.SUCCESS,
            detail: "",
            timestamp: "01/09",
          },
          {
            kind: SagaStepKind.STOCK_RESERVED,
            status: SagaStepStatus.SUCCESS,
            detail: "",
            timestamp: "01/09",
          },
          {
            kind: SagaStepKind.PAYMENT,
            status: SagaStepStatus.SKIPPED,
            detail: "Đơn bị hủy trước khi có thanh toán",
            timestamp: "01/09",
          },
          {
            kind: SagaStepKind.COMPENSATION,
            status: SagaStepStatus.COMPENSATED,
            detail: "Đã hoàn kho",
            timestamp: "01/09",
          },
        ]}
      />,
    );
    expect(screen.getAllByTestId("timeline-saga-step")).toHaveLength(4);
    const failures = screen.getAllByTestId("timeline-failure");
    expect(failures).toHaveLength(1);
    expect(failures[0]).toHaveTextContent("Đã hoàn kho");
    const alert = screen.getByRole("alert");
    expect(alert).toHaveTextContent("Đã hoàn kho");
    expect(screen.getByRole("button", { name: "Mua lại" })).toBeInTheDocument();
  });

  it("shows a pending saga step without a failure item or alert", () => {
    render(
      <OrderTimeline
        orderId="o1"
        shipment={null}
        sagaSteps={[
          {
            kind: SagaStepKind.ORDER_CREATED,
            status: SagaStepStatus.SUCCESS,
            detail: "",
            timestamp: "01/09",
          },
          {
            kind: SagaStepKind.PAYMENT,
            status: SagaStepStatus.PENDING,
            detail: "Đang chờ",
            timestamp: "",
          },
        ]}
      />,
    );
    expect(screen.getAllByTestId("timeline-saga-step")).toHaveLength(2);
    expect(screen.queryByTestId("timeline-failure")).toBeNull();
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("names every step of the contract in Vietnamese and keeps an unknown one neutral", () => {
    const kinds = proto3
      .getEnumType(SagaStepKind)
      .values.map((v) => v.no as SagaStepKind)
      .concat(99 as SagaStepKind);
    render(
      <OrderTimeline
        shipment={null}
        sagaSteps={kinds.map((kind) => ({
          kind,
          status: 99 as SagaStepStatus,
          detail: "",
          timestamp: "",
        }))}
      />,
    );
    const titles = screen
      .getAllByTestId("timeline-saga-step")
      .map((item) => item.textContent);
    expect(new Set(titles).size).toBe(kinds.length - 1);
    expect(titles.at(-1)).toBe(titles[0]);
    for (const title of titles) expect(title).not.toMatch(/^$|_/);
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("omits the recovery action when no order id is given", () => {
    render(
      <OrderTimeline
        shipment={null}
        sagaSteps={[
          {
            kind: SagaStepKind.COMPENSATION,
            status: SagaStepStatus.COMPENSATED,
            detail: "x",
            timestamp: "",
          },
        ]}
      />,
    );
    expect(screen.getByRole("alert")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Mua lại" })).toBeNull();
  });
});

describe("OrderTimelineSection", () => {
  it("renders the timeline from the shipment and saga of the order", async () => {
    vi.mocked(getShipmentTracking).mockResolvedValue(shipmentWithCheckpoints);
    vi.mocked(getSagaState).mockResolvedValue([]);
    render(await OrderTimelineSection({ orderId: "o1" }));
    expect(getShipmentTracking).toHaveBeenCalledWith("o1");
    expect(getSagaState).toHaveBeenCalledWith("o1");
    expect(screen.getByTestId("order-timeline")).toHaveTextContent("TRK123");
  });
});
