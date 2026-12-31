import type { Metadata } from "next";
import { notFound } from "next/navigation";

import { ParcelDetailView } from "@/features/parcels/ParcelDetailView";
import { toDeliveryRow } from "@/features/parcels/domain/delivery";
import { toEventRow, toParcelRow } from "@/features/parcels/domain/rows";
import { loadProvinces } from "@/lib/provinces";
import { canEdit, load } from "@/lib/session";

export const metadata: Metadata = {
  title: "Chi tiết kiện",
  referrer: "no-referrer",
};

export default async function ParcelPage({
  params,
}: {
  params: Promise<{ code: string }>;
}) {
  const { code } = await params;
  const path = `/parcels/${encodeURIComponent(code)}`;
  const answer = await load(path, ({ logistics }) =>
    logistics.getParcel({ code }),
  );
  if (!answer.ok && answer.code === "not_found") notFound();
  const parcel = answer.ok ? answer.value.parcel : undefined;
  const delivery = parcel
    ? await load(path, ({ order }) =>
        order.getDeliveryDetails({ orderId: parcel.orderId }),
      )
    : undefined;
  const provinces = parcel ? await loadProvinces() : [];
  return (
    <ParcelDetailView
      parcel={parcel && toParcelRow(parcel, provinces)}
      delivery={
        delivery?.ok ? toDeliveryRow(delivery.value, provinces) : undefined
      }
      events={answer.ok ? answer.value.events.map(toEventRow) : []}
      canEdit={await canEdit()}
      problem={answer.ok ? undefined : answer.code}
    />
  );
}
