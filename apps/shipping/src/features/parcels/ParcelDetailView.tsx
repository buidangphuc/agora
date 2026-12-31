import { formatPrice } from "@fe-platform/ui";
import { Descriptions } from "@fe-platform/ui/adapters/Descriptions";
import { Timeline } from "@fe-platform/ui/adapters/Timeline";

import { Delivery } from "./Delivery";
import { DetailMoves } from "./DetailMoves";
import { Problem } from "./Problem";
import type { DeliveryRow } from "./domain/delivery";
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
  delivery,
  events,
  canEdit,
  problem,
}: {
  parcel?: ParcelRow;
  delivery?: DeliveryRow;
  events: EventRow[];
  canEdit: boolean;
  problem?: string;
}) {
  const shown = problem ? undefined : parcel;
  return (
    <div className="space-y-4">
      {shown ? (
        <h1 className="text-2xl font-bold text-text-primary">
          Kiện {shown.code}
        </h1>
      ) : (
        <Problem kind={problem ?? "unavailable"} />
      )}
      {canEdit ? <DetailMoves parcel={shown} /> : null}
      {shown ? (
        <>
          <Descriptions items={items(shown)} />
          <Delivery delivery={delivery} />
          <Timeline
            emptyText="Chưa có lịch sử"
            items={events.map((event) => ({
              key: String(event.version),
              title: stateText(event.state),
              time: event.at,
              description: detail(event),
            }))}
          />
        </>
      ) : null}
    </div>
  );
}
