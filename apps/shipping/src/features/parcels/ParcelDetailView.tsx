import { formatMoney } from "@fe-platform/ui";
import { Descriptions } from "@fe-platform/ui/adapters/Descriptions";
import { Link } from "@fe-platform/ui/adapters/Link";
import { PageHeader } from "@fe-platform/ui/adapters/PageHeader";
import { StatusTag } from "@fe-platform/ui/adapters/StatusTag";
import { Timeline } from "@fe-platform/ui/adapters/Timeline";
import type { ReactNode } from "react";

import { DetailMoves } from "./DetailMoves";
import { shopHref } from "./ParcelTable";
import { Problem } from "./Problem";
import type { EventRow, ParcelRow } from "./domain/rows";
import {
  directionText,
  reasonText,
  stateMeaning,
  stateText,
} from "./domain/words";

function items(parcel: ParcelRow) {
  return [
    [
      "Trạng thái",
      <StatusTag key="state" meaning={stateMeaning(parcel.state)}>
        {stateText(parcel.state)}
      </StatusTag>,
    ],
    ["Chiều", directionText(parcel.direction)],
    ["Mã đơn", parcel.orderId],
    [
      "Shop",
      <Link key="shop" href={shopHref(parcel.shopId)} variant="ghost" size="sm">
        {parcel.shopName}
      </Link>,
    ],
    ["Từ", parcel.fromProvince],
    ["Đến", parcel.toProvince],
    ["Thu hộ", formatMoney(parcel.amountToCollect)],
    ["Giá trị hàng", formatMoney(parcel.goodsValue)],
    ["Hẹn giao", parcel.promisedAt],
    ["Số lần giao hỏng", String(parcel.attempts)],
  ].map(([label, value]) => ({
    key: String(label),
    label: String(label),
    children: value,
  }));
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
  listPath = "/parcels",
}: {
  parcel?: ParcelRow;
  delivery?: ReactNode;
  events: EventRow[];
  canEdit: boolean;
  problem?: string;
  listPath?: string;
}) {
  const shown = problem ? undefined : parcel;
  return (
    <div className="space-y-4">
      <PageHeader
        app="work"
        title={shown ? `Kiện ${shown.code}` : "Chi tiết kiện"}
        back={{
          href: listPath,
          label: listPath === "/incidents" ? "Sự cố" : "Kiện hàng",
        }}
      />
      {shown ? null : <Problem kind={problem ?? "unavailable"} />}
      {canEdit ? <DetailMoves parcel={shown} /> : null}
      {shown ? (
        <>
          <Descriptions items={items(shown)} />
          {delivery}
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
