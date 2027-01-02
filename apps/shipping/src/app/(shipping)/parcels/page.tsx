import type { Metadata } from "next";

import { ParcelsView } from "@/features/parcels/ParcelsView";
import {
  type SearchParams,
  listHref,
  listRequest,
  parseFilters,
  withoutSearch,
} from "@/features/parcels/domain/filters";
import { toParcelRow } from "@/features/parcels/domain/rows";
import { loadProvinces } from "@/lib/provinces";
import { canEdit, load } from "@/lib/session";
import { shopNames } from "@/lib/shops";

export const metadata: Metadata = {
  title: "Kiện hàng",
  referrer: "no-referrer",
};

export default async function ParcelsPage({
  searchParams,
}: {
  searchParams: Promise<SearchParams>;
}) {
  const params = await searchParams;
  const filters = parseFilters(params);
  const answer = await load(
    withoutSearch(listHref(filters)),
    async ({ logistics, shop }) => {
      const list = await logistics.listParcels(listRequest(filters));
      const ids = list.parcels.map((parcel) => parcel.shopId);
      const shops = await shopNames(shop, [...ids, filters.shopId]);
      return { ...list, shops };
    },
  );
  const provinces = await loadProvinces();
  return (
    <ParcelsView
      rows={
        answer.ok
          ? answer.value.parcels.map((p) =>
              toParcelRow(p, provinces, answer.value.shops),
            )
          : []
      }
      filters={filters}
      params={params}
      shopName={answer.ok ? answer.value.shops[filters.shopId] : undefined}
      nextPageToken={answer.ok ? answer.value.nextPageToken : ""}
      canEdit={await canEdit()}
      provinces={provinces}
      problem={answer.ok ? undefined : answer.code}
    />
  );
}
