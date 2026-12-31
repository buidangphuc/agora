import type { Metadata } from "next";
import { notFound } from "next/navigation";

import { ParcelDetailView } from "@/features/parcels/ParcelDetailView";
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
  const answer = await load(
    `/parcels/${encodeURIComponent(code)}`,
    ({ logistics }) => logistics.getParcel({ code }),
  );
  if (!answer.ok && answer.code === "not_found") notFound();
  const parcel = answer.ok ? answer.value.parcel : undefined;
  return (
    <ParcelDetailView
      parcel={parcel && toParcelRow(parcel, await loadProvinces())}
      events={answer.ok ? answer.value.events.map(toEventRow) : []}
      canEdit={await canEdit()}
      problem={answer.ok ? undefined : answer.code}
    />
  );
}
