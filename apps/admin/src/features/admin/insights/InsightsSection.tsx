import type { InsightParams, fetchInsights } from "@/lib/gateway/insights";

import { AccountsPanel } from "./AccountsPanel";
import { AiSurfacesPanel } from "./AiSurfacesPanel";
import { ExperimentsPanel } from "./ExperimentsPanel";
import { PlacementsPanel } from "./PlacementsPanel";
import { RetentionPanel } from "./RetentionPanel";

export function InsightsSection({
  insights,
  params,
  flagText,
}: {
  insights: Awaited<ReturnType<typeof fetchInsights>>;
  params: InsightParams;
  flagText: string;
}) {
  const keep = {
    window: String(params.windowHours),
    weeks: String(params.weeks),
    range: String(params.rangeDays),
    ...(flagText ? { flag: flagText } : {}),
  };
  return (
    <div className="space-y-6">
      <PlacementsPanel
        keep={keep}
        recommendation={insights.recommendation}
        search={insights.search}
        windowHours={params.windowHours}
      />
      <AccountsPanel result={insights.accounts} />
      <RetentionPanel
        keep={keep}
        result={insights.retention}
        accounts={insights.accounts}
        weeks={params.weeks}
      />
      <ExperimentsPanel
        keep={keep}
        result={insights.experiment}
        flag={flagText}
        rangeDays={params.rangeDays}
      />
      <AiSurfacesPanel
        keep={keep}
        result={insights.aiSurfaces}
        rangeDays={params.rangeDays}
      />
    </div>
  );
}
