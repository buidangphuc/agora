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

export const metadata: Metadata = {
  title: "Kiện hàng",
  referrer: "no-referrer",
};

export default async function ParcelsPage({
  searchParams,
}: {
  searchParams: Promise<SearchParams>;
}) {
  const filters = parseFilters(await searchParams);
  const answer = await load(withoutSearch(listHref(filters)), ({ logistics }) =>
    logistics.listParcels(listRequest(filters)),
  );
  const provinces = await loadProvinces();
  return (
    <ParcelsView
      rows={
        answer.ok
          ? answer.value.parcels.map((p) => toParcelRow(p, provinces))
          : []
      }
      filters={filters}
      nextPageToken={answer.ok ? answer.value.nextPageToken : ""}
      canEdit={await canEdit()}
      provinces={provinces}
      problem={answer.ok ? undefined : answer.code}
    />
  );
}
