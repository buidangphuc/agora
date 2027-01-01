import React from "react";

import type { Tone } from "@/components/ui/tones";
import { formatDateTime } from "@/domain/dateTime";
import type {
  TrackingResult,
  ViewSagaStep,
  ViewTracking,
} from "@/lib/gateway/orders";
import { ParcelReason } from "@fe-platform/contract/platform/logistics/v1/logistics_pb";
import {
  SagaStepKind,
  SagaStepStatus,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import {
  SHIPPING_BRAND,
  parcelReasonText,
  parcelStateText,
} from "@fe-platform/contract/views/parcels";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Empty } from "@fe-platform/ui/adapters/Empty";
import { Timeline, type TimelineItem } from "@fe-platform/ui/adapters/Timeline";
import { ReorderButton } from "./OrderActionButtons";

const STEP_TITLES: Record<SagaStepKind, string> = {
  [SagaStepKind.UNSPECIFIED]: "Bước không xác định",
  [SagaStepKind.ORDER_CREATED]: "1. Khởi tạo đơn hàng",
  [SagaStepKind.STOCK_RESERVED]: "2. Giữ tồn kho",
  [SagaStepKind.PAYMENT]: "3. Thanh toán",
  [SagaStepKind.CONFIRMATION]: "4. Xác nhận và giao vận",
  [SagaStepKind.COMPENSATION]: "4. Hoàn tác và trả tồn kho",
};

const STEP_TONES: Record<SagaStepStatus, Tone> = {
  [SagaStepStatus.UNSPECIFIED]: "neutral",
  [SagaStepStatus.PENDING]: "warning",
  [SagaStepStatus.SUCCESS]: "success",
  [SagaStepStatus.SKIPPED]: "neutral",
  [SagaStepStatus.COMPENSATED]: "danger",
};

function stepTitle(step: ViewSagaStep): string {
  return STEP_TITLES[step.kind] ?? STEP_TITLES[SagaStepKind.UNSPECIFIED];
}

function isFailure(step: ViewSagaStep): boolean {
  return step.status === SagaStepStatus.COMPENSATED;
}

function checkpointItems(parcel: ViewTracking): TimelineItem[] {
  return [...parcel.steps].reverse().map((step, i) => ({
    key: `${step.occurredAt}-${i}`,
    testId: "timeline-checkpoint",
    title: parcelStateText(step.state, "vi"),
    description: [
      step.reason !== ParcelReason.UNSPECIFIED
        ? parcelReasonText(step.reason, "vi")
        : "",
      step.occurredAt ? formatDateTime(step.occurredAt) : "",
    ]
      .filter(Boolean)
      .join(" · "),
    tone: i === 0 ? "primary" : "neutral",
    current: i === 0,
  }));
}

function sagaItems(steps: ViewSagaStep[]): TimelineItem[] {
  return steps.map((s, i) => {
    const failed = isFailure(s);
    return {
      key: `${s.kind}-${i}`,
      testId: "timeline-saga-step",
      tone: STEP_TONES[s.status] ?? "neutral",
      title: failed ? (
        <span data-testid="timeline-failure" className="block">
          <span className="block">{stepTitle(s)}</span>
          {s.detail && (
            <span className="block font-normal text-danger">{s.detail}</span>
          )}
          {s.timestamp && (
            <span className="block font-normal text-text-disabled">
              {s.timestamp}
            </span>
          )}
        </span>
      ) : (
        stepTitle(s)
      ),
      description: failed
        ? undefined
        : [s.detail, s.timestamp].filter(Boolean).join(" · "),
    };
  });
}

/**
 * Order timeline on `Timeline`: the moves of the parcel (newest first), else the
 * saga steps with an explicit failure checkpoint, else Empty. Server-compatible.
 * Pass `orderId` to offer "Mua lại" in the failure alert.
 */
export function OrderTimeline({
  tracking,
  awaitsParcel = false,
  sagaSteps,
  orderId,
}: {
  tracking: TrackingResult | null;
  awaitsParcel?: boolean;
  sagaSteps: ViewSagaStep[];
  orderId?: string;
}) {
  const parcel = tracking?.status === "ok" ? tracking.parcel : null;
  const waiting = tracking?.status === "waiting" && awaitsParcel;
  const unavailable = tracking?.status === "unavailable";
  const hasSaga = sagaSteps.length > 0;
  const failure = !parcel
    ? sagaSteps.find((s) => isFailure(s) && s.detail) ||
      sagaSteps.find(isFailure)
    : undefined;

  return (
    <div
      data-testid="order-timeline"
      className="rounded-2xl border border-border-subtle bg-surface-card p-4 shadow-card sm:p-6"
    >
      <div className="border-b border-border-subtle pb-4">
        <h2 className="text-lg font-semibold text-text-primary">
          Hành trình đơn hàng
        </h2>
        {parcel && (
          <p className="mt-1 break-words text-sm text-text-secondary">
            {SHIPPING_BRAND.vi} · Mã vận đơn:{" "}
            <span className="font-semibold text-text-primary">
              {parcel.code || "—"}
            </span>{" "}
            ·{" "}
            <span className="font-medium text-text-primary">
              {parcelStateText(parcel.state, "vi")}
            </span>
          </p>
        )}
      </div>

      {failure && (
        <div className="mt-4">
          <Alert
            type="error"
            title="Đơn hàng không hoàn tất"
            description={
              failure.detail ||
              "Thanh toán hoặc giữ hàng thất bại, đơn đã được hoàn tác."
            }
            action={orderId ? <ReorderButton orderId={orderId} /> : undefined}
          />
        </div>
      )}

      <div className="mt-6 flex flex-col gap-4">
        {waiting && (
          <p className="text-sm text-text-secondary">Đang chờ tạo kiện</p>
        )}
        {unavailable && (
          <Alert type="warning" description="Chưa tải được hành trình" />
        )}
        {parcel ? (
          <Timeline items={checkpointItems(parcel)} />
        ) : hasSaga ? (
          <div data-testid="timeline-saga">
            <Timeline items={sagaItems(sagaSteps)} />
          </div>
        ) : (
          !waiting &&
          !unavailable && (
            <div data-testid="timeline-empty">
              <Empty description="Chưa có thông tin vận chuyển cho đơn hàng này." />
            </div>
          )
        )}
      </div>
    </div>
  );
}
