import { proto3 } from "@bufbuild/protobuf";
import {
  SagaStepKind,
  SagaStepStatus,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import { render, screen } from "@testing-library/react";
import React from "react";
import { describe, expect, it, vi } from "vitest";

import {
  type ViewTracking,
  getSagaState,
  getTracking,
} from "@/lib/gateway/orders";
import { formatDateTime } from "@/domain/dateTime";
import {
  ParcelDirection,
  ParcelReason,
  ParcelState,
} from "@fe-platform/contract/platform/logistics/v1/logistics_pb";
import { OrderStatus } from "@fe-platform/contract/platform/order/v1/order_pb";

import { OrderTimeline } from "./OrderTimeline";
import { OrderTimelineSection } from "./OrderTimelineSection";

vi.mock("next/navigation", () => ({
  useRouter: () => ({ push: vi.fn() }),
}));
vi.mock("@/lib/gateway/orders", () => ({
  getSagaState: vi.fn(),
  getTracking: vi.fn(),
}));
vi.mock("./actions", () => ({
  reorderAction: vi.fn(),
  cancelOrderAction: vi.fn(),
}));

const parcel: ViewTracking = {
  code: "CC123",
  direction: ParcelDirection.TO_BUYER,
  state: ParcelState.OUT_FOR_DELIVERY,
  attempts: 1,
  promisedAt: "",
  deliveredAt: "",
  steps: [
    {
      state: ParcelState.PICKED_UP,
      reason: ParcelReason.UNSPECIFIED,
      occurredAt: "2026-09-01T03:00:00.000Z",
    },
    {
      state: ParcelState.DELIVERY_FAILED,
      reason: ParcelReason.NO_ANSWER,
      occurredAt: "2026-09-02T01:00:00.000Z",
    },
  ],
};
const found = { status: "ok" as const, parcel };
const waiting = { status: "waiting" as const };
const sagaStep = {
  kind: SagaStepKind.STOCK_RESERVED,
  status: SagaStepStatus.SUCCESS,
  detail: "ok",
  timestamp: "01/09",
};
const shipped = {
  id: "o1",
  status: OrderStatus.SHIPPED,
  trackingNumber: "CC123",
  deliveredAt: "",
};

describe("OrderTimeline", () => {
  it("shows the carrier, the code and the state of the parcel", () => {
    render(<OrderTimeline tracking={found} sagaSteps={[sagaStep]} />);
    const card = screen.getByTestId("order-timeline");
    expect(card).toHaveTextContent(
      "Chuồn Chuồn · Mã vận đơn: CC123 · Đang giao hàng",
    );
    expect(screen.getAllByTestId("timeline-checkpoint")).toHaveLength(2);
    expect(screen.queryByTestId("timeline-saga")).toBeNull();
  });

  it("falls back to saga steps when there are no checkpoints", () => {
    render(
      <OrderTimeline
        tracking={null}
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

  it("shows an empty state when there is neither parcel nor saga", () => {
    render(<OrderTimeline tracking={null} sagaSteps={[]} />);
    expect(screen.getByTestId("timeline-empty")).toBeInTheDocument();
  });

  it("lists the moves of the parcel newest first", () => {
    render(<OrderTimeline tracking={found} sagaSteps={[]} />);
    const items = screen.getAllByTestId("timeline-checkpoint");
    expect(items[0]).toHaveTextContent("Giao không thành công");
    expect(items[0]).toHaveTextContent(
      `Không liên lạc được · ${formatDateTime("2026-09-02T01:00:00.000Z")}`,
    );
    expect(items[0]).toHaveAttribute("aria-current", "step");
    expect(items[1]).toHaveTextContent("Đã lấy hàng");
    expect(items[1]).not.toHaveTextContent("Không xác định");
    expect(items[1]).not.toHaveAttribute("aria-current");
  });

  it("says that the parcel is awaited", () => {
    const first = render(
      <OrderTimeline tracking={waiting} awaitsParcel sagaSteps={[]} />,
    );
    expect(screen.getByText("Đang chờ tạo kiện")).toBeInTheDocument();
    expect(screen.queryByTestId("timeline-empty")).toBeNull();
    first.unmount();

    render(<OrderTimeline tracking={waiting} sagaSteps={[sagaStep]} />);
    expect(screen.queryByText("Đang chờ tạo kiện")).toBeNull();
    expect(screen.getByTestId("timeline-saga")).toBeInTheDocument();
  });

  it("says that the journey did not load and keeps the order steps", () => {
    render(
      <OrderTimeline
        tracking={{ status: "unavailable" }}
        sagaSteps={[sagaStep]}
      />,
    );
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Chưa tải được hành trình",
    );
    expect(screen.getByTestId("timeline-saga")).toBeInTheDocument();
    expect(screen.queryByTestId("timeline-empty")).toBeNull();
  });

  it("surfaces a failed saga as the failure checkpoint with a recovery action", () => {
    render(
      <OrderTimeline
        orderId="o1"
        tracking={null}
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
        tracking={null}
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
        tracking={null}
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
        tracking={null}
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
  it("renders the timeline from the parcel and saga of the order", async () => {
    vi.mocked(getTracking).mockResolvedValue(found);
    vi.mocked(getSagaState).mockResolvedValue([]);
    render(await OrderTimelineSection({ order: shipped }));
    expect(getTracking).toHaveBeenCalledWith("o1");
    expect(getSagaState).toHaveBeenCalledWith("o1");
    expect(screen.getByTestId("order-timeline")).toHaveTextContent("CC123");
  });

  it("asks for no parcel before the hand-over", async () => {
    vi.mocked(getTracking).mockClear();
    vi.mocked(getSagaState).mockResolvedValue([sagaStep]);
    render(
      await OrderTimelineSection({
        order: { ...shipped, status: OrderStatus.PENDING, trackingNumber: "" },
      }),
    );
    expect(getTracking).not.toHaveBeenCalled();
    expect(screen.queryByText("Đang chờ tạo kiện")).toBeNull();
    expect(screen.getByTestId("timeline-saga")).toBeInTheDocument();
  });

  it("awaits a parcel only on an undelivered shipped order", async () => {
    vi.mocked(getTracking).mockResolvedValue(waiting);
    vi.mocked(getSagaState).mockResolvedValue([]);
    const first = render(await OrderTimelineSection({ order: shipped }));
    expect(screen.getByText("Đang chờ tạo kiện")).toBeInTheDocument();
    first.unmount();

    render(
      await OrderTimelineSection({
        order: { ...shipped, status: OrderStatus.CANCELLED },
      }),
    );
    expect(screen.queryByText("Đang chờ tạo kiện")).toBeNull();
    expect(screen.getByTestId("timeline-empty")).toBeInTheDocument();
  });
});
