import type { Metadata } from "next";

import { OverviewView } from "@/features/parcels/OverviewView";
import { load } from "@/lib/session";

export const metadata: Metadata = {
  title: "Tổng quan",
  referrer: "no-referrer",
};

export default async function OverviewPage() {
  const answer = await load("/overview", ({ logistics }) =>
    logistics.getParcelStats({}),
  );
  if (!answer.ok) return <OverviewView problem={answer.code} />;
  const { states, late, stuck, deliveredToday } = answer.value;
  return (
    <OverviewView
      stats={{
        byState: Object.fromEntries(
          states.map((row) => [row.state, Number(row.count)]),
        ),
        late: Number(late),
        stuck: Number(stuck),
        deliveredToday: Number(deliveredToday),
      }}
    />
  );
}
