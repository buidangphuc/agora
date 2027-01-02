import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { Suspense } from "react";

import { DeliveryLoading } from "@/features/parcels/Delivery";
import { ParcelDetailView } from "@/features/parcels/ParcelDetailView";
import {
  type SearchParams,
  listPathFrom,
} from "@/features/parcels/domain/filters";
import { toEventRow, toParcelRow } from "@/features/parcels/domain/rows";
import { loadProvinces } from "@/lib/provinces";
import { canEdit, load } from "@/lib/session";
import { shopNames } from "@/lib/shops";

import { ParcelDelivery } from "./ParcelDelivery";

export const metadata: Metadata = {
  title: "Chi tiết kiện",
  referrer: "no-referrer",
};

export default async function ParcelPage({
  params,
  searchParams,
}: {
  params: Promise<{ code: string }>;
  searchParams: Promise<SearchParams>;
}) {
  const { code } = await params;
  const path = `/parcels/${encodeURIComponent(code)}`;
  const { from } = await searchParams;
  const listPath = listPathFrom(from);
  const here =
    listPath === "/parcels"
      ? path
      : `${path}?from=${encodeURIComponent(listPath)}`;
  const answer = await load(here, async ({ logistics, shop }) => {
    const found = await logistics.getParcel({ code });
    const shops = await shopNames(shop, [found.parcel?.shopId ?? ""]);
    return { ...found, shops };
  });
  if (!answer.ok && answer.code === "not_found") notFound();
  const parcel = answer.ok ? answer.value.parcel : undefined;
  const provinces = parcel ? await loadProvinces() : [];
  return (
    <ParcelDetailView
      listPath={listPath}
      parcel={
        answer.ok && parcel
          ? toParcelRow(parcel, provinces, answer.value.shops)
          : undefined
      }
      delivery={
        parcel && (
          <Suspense key={String(parcel.version)} fallback={<DeliveryLoading />}>
            <ParcelDelivery
              path={here}
              orderId={parcel.orderId}
              provinces={provinces}
            />
          </Suspense>
        )
      }
      events={answer.ok ? answer.value.events.map(toEventRow) : []}
      canEdit={await canEdit()}
      problem={answer.ok ? undefined : answer.code}
    />
  );
}
