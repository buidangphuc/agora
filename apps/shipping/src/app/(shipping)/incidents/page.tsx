import { ParcelState } from "@fe-platform/contract/platform/logistics/v1/logistics_pb";
import type { Metadata } from "next";

import { IncidentsView } from "@/features/parcels/IncidentsView";
import { PAGE_SIZE } from "@/features/parcels/domain/filters";
import { toParcelRow } from "@/features/parcels/domain/rows";
import { loadProvinces } from "@/lib/provinces";
import { canEdit, load } from "@/lib/session";
import { shopNames } from "@/lib/shops";

export const metadata: Metadata = {
  title: "Sự cố",
  referrer: "no-referrer",
};

export default async function IncidentsPage() {
  const answer = await load("/incidents", async ({ logistics, shop }) => {
    const lists = await Promise.all(
      [
        { states: [ParcelState.DELIVERY_FAILED] },
        { stuckOnly: true },
        { states: [ParcelState.LOST, ParcelState.DAMAGED] },
      ].map((filter) =>
        logistics.listParcels({ ...filter, pageSize: PAGE_SIZE }),
      ),
    );
    const shops = await shopNames(
      shop,
      lists.flatMap((list) => list.parcels.map((parcel) => parcel.shopId)),
    );
    return { lists, shops };
  });
  const provinces = await loadProvinces();
  const [failed, stuck, lost] = answer.ok
    ? answer.value.lists.map((list) =>
        list.parcels.map((parcel) =>
          toParcelRow(parcel, provinces, answer.value.shops),
        ),
      )
    : [[], [], []];
  return (
    <IncidentsView
      failed={failed}
      stuck={stuck}
      lost={lost}
      canEdit={await canEdit()}
      problem={answer.ok ? undefined : answer.code}
    />
  );
}
