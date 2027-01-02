import { BoxLink as Link } from "@fe-platform/ui/adapters/BoxLink";
import { Card, CardContent } from "@fe-platform/ui/adapters/Card";
import { PageHeader } from "@fe-platform/ui/adapters/PageHeader";
import { Statistic } from "@fe-platform/ui/adapters/Statistic";

import { Problem } from "./Problem";
import { listHref, parseFilters } from "./domain/filters";
import { STATES } from "./domain/moves";
import { stateText } from "./domain/words";

export interface ParcelStats {
  byState: Record<number, number>;
  late: number;
  stuck: number;
  deliveredToday: number;
}

const DELIVERED = 5;

function cards(stats: ParcelStats) {
  const all = parseFilters({});
  return [
    ...STATES.map((state) => ({
      title: stateText(state),
      value: stats.byState[state] ?? 0,
      href: listHref(all, { state }),
    })),
    {
      title: "Trễ hẹn",
      value: stats.late,
      href: listHref(all, { late: true }),
    },
    {
      title: "Đứng yên",
      value: stats.stuck,
      href: listHref(all, { stuck: true }),
    },
    {
      title: "Giao hôm nay",
      value: stats.deliveredToday,
      href: listHref(all, { state: DELIVERED }),
    },
  ];
}

export function OverviewView({
  stats,
  problem,
}: {
  stats?: ParcelStats;
  problem?: string;
}) {
  return (
    <div className="space-y-4">
      <PageHeader app="work" title="Tổng quan" />
      {problem || !stats ? (
        <Problem kind={problem ?? "unavailable"} />
      ) : (
        <ul className="grid grid-cols-2 gap-3 md:grid-cols-4">
          {cards(stats).map((card) => (
            <li key={card.title}>
              <Link href={card.href} className="block">
                <Card hoverable>
                  <CardContent>
                    <Statistic title={card.title} value={String(card.value)} />
                  </CardContent>
                </Card>
              </Link>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
