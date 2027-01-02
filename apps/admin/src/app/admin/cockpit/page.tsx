import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";
import type { Metadata } from "next";

import { Cockpit } from "@/features/admin/Cockpit";
import { InsightsSection } from "@/features/admin/insights/InsightsSection";
import { OrderForbidden } from "@/features/orders/OrderRefusal";
import { engineerTools } from "@/lib/engineerTools";
import { fetchCockpit } from "@/lib/gateway/cockpit";
import { fetchInsights, parseInsightParams } from "@/lib/gateway/insights";
import { requirePermission } from "@/lib/gateway/permission";
import { getToken } from "@/lib/gateway/session";

export const metadata: Metadata = {
  title: "Tổng quan",
  description: "Số liệu đơn hàng, giá trị hàng bán và các báo cáo của sàn.",
  referrer: "no-referrer",
};

export const dynamic = "force-dynamic";

// Session check and first fetch both happen server-side. The scope decode is for
// gating the render only; the gateway enforces `insight.view` on the data itself.
type SearchParams = Record<string, string | string[] | undefined>;

export default function CockpitPage(): Promise<React.ReactNode>;
export default function CockpitPage(props: {
  searchParams: SearchParams;
}): Promise<React.ReactNode>;
export default function CockpitPage(props: {
  searchParams?: Promise<SearchParams>;
}): Promise<React.ReactNode>;
export default async function CockpitPage(props?: {
  searchParams?: SearchParams | Promise<SearchParams>;
}): Promise<React.ReactNode> {
  const searchParams: SearchParams = (await props?.searchParams) ?? {};
  const { principal, allowed } = requirePermission("insight.view");
  const token = getToken();
  if (!principal || !token) {
    redirectGuestToLogin("/admin/cockpit");
    return null;
  }

  if (!allowed) return <OrderForbidden />;

  const result = await fetchCockpit(token);
  if (result.status === "unauthenticated") {
    redirectGuestToLogin("/admin/cockpit");
    return null;
  }
  if (result.status === "forbidden") {
    return <OrderForbidden />;
  }
  const params = parseInsightParams(searchParams);
  const insights = await fetchInsights(params);
  const reports = [
    insights.recommendation,
    insights.search,
    insights.retention,
    insights.experiment,
    insights.aiSurfaces,
    insights.accounts,
  ];
  if (reports.some((r) => r.status === "unauthenticated")) {
    redirectGuestToLogin("/admin/cockpit");
    return null;
  }
  if (reports.some((r) => r.status === "forbidden")) {
    return <OrderForbidden />;
  }
  const rawFlag = searchParams.flag;
  const flagText = (Array.isArray(rawFlag) ? rawFlag[0] : rawFlag) ?? "";
  return (
    <Cockpit
      initial={result.status === "ok" ? result.data : null}
      linkListings={principal.scopes.includes("moderation.view")}
      linkReports={principal.scopes.includes("report.view")}
      linkUsers={principal.scopes.includes("user.view")}
      linkDisputes={principal.scopes.includes("dispute.view")}
      linkAudit={principal.scopes.includes("audit.view")}
      linkReferrals={principal.scopes.includes("referral.view")}
      tools={engineerTools(process.env)}
      reports={
        <InsightsSection
          insights={insights}
          params={params}
          flagText={flagText}
        />
      }
    />
  );
}
