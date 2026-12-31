import { formatPrice } from "@fe-platform/ui";
import { Descriptions } from "@fe-platform/ui/adapters/Descriptions";
import { Timeline } from "@fe-platform/ui/adapters/Timeline";

import { DetailMoves } from "./DetailMoves";
import { Problem } from "./Problem";
import type { EventRow, ParcelRow } from "./domain/rows";
import { directionText, reasonText, stateText } from "./domain/words";

function items(parcel: ParcelRow) {
  return [
    ["Trạng thái", stateText(parcel.state)],
    ["Chiều", directionText(parcel.direction)],
    ["Mã đơn", parcel.orderId],
    ["Mã shop", parcel.shopId],
    ["Từ", parcel.fromProvince],
    ["Đến", parcel.toProvince],
    ["Thu hộ", formatPrice(parcel.amountToCollect)],
    ["Giá trị hàng", formatPrice(parcel.goodsValue)],
    ["Hẹn giao", parcel.promisedAt],
    ["Số lần giao hỏng", String(parcel.attempts)],
  ].map(([label, value]) => ({ key: label, label, children: value }));
}

function detail(event: EventRow): string {
  return [
    event.reason ? reasonText(event.reason) : "",
    event.note,
    event.actorId ? `Người thực hiện: ${event.actorId}` : "",
  ]
    .filter(Boolean)
    .join(" · ");
}

export function ParcelDetailView({
  parcel,
  events,
  canEdit,
  problem,
}: {
  parcel?: ParcelRow;
  events: EventRow[];
  canEdit: boolean;
  problem?: string;
}) {
  if (problem || !parcel) return <Problem kind={problem ?? "unavailable"} />;
  return (
    <div className="space-y-4">
      <h1 className="text-2xl font-bold text-text-primary">
        Kiện {parcel.code}
      </h1>
      {canEdit ? <DetailMoves parcel={parcel} /> : null}
      <Descriptions items={items(parcel)} />
      <Timeline
        emptyText="Chưa có lịch sử"
        items={events.map((event) => ({
          key: String(event.version),
          title: stateText(event.state),
          time: event.at,
          description: detail(event),
        }))}
      />
    </div>
  );
}
