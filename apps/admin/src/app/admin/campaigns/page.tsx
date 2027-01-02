import { trailOf } from "@/domain/cursorTrail";
import {
  GATEWAY_DENIED,
  NO_PERMISSION_TITLE,
} from "@fe-platform/contract/views/access";
import type { Metadata } from "next";

import {
  type CampaignFilter,
  CampaignListView,
} from "@/features/campaigns/CampaignListView";
import {
  type CampaignFilterStatus,
  listCampaigns,
} from "@/lib/gateway/campaigns";
import { requirePermission } from "@/lib/gateway/permission";
import { getToken } from "@/lib/gateway/session";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";
import { LinkButton } from "@fe-platform/ui/adapters/LinkButton";
import { Result } from "@fe-platform/ui/adapters/Result";

export const metadata: Metadata = {
  title: "Chiến dịch flash sale",
  description: "Xem, lọc, sửa và hủy chiến dịch flash sale.",
  referrer: "no-referrer",
};

export const dynamic = "force-dynamic";

type SearchParams = Record<string, string | string[] | undefined>;

const PATH = "/admin/campaigns";
const MAX_PARAM = 200;

function param(sp: SearchParams, key: string): string {
  const v = sp[key];
  const s = (Array.isArray(v) ? v[0] : v)?.trim() ?? "";
  return s.length > MAX_PARAM ? "" : s;
}

function Forbidden({ subTitle }: { subTitle: string }) {
  return (
    <Result
      status="403"
      title={NO_PERMISSION_TITLE}
      subTitle={subTitle}
      extra={<LinkButton href="/">Quay lại trang chủ</LinkButton>}
    />
  );
}

const STATUSES: CampaignFilterStatus[] = [
  "scheduled",
  "active",
  "ended",
  "cancelled",
];

export default async function CampaignsPage({
  searchParams,
}: {
  searchParams: Promise<SearchParams>;
}) {
  const sp = await searchParams;
  const { principal, allowed } = requirePermission("campaign.view");
  const token = getToken();
  if (!principal || !token) {
    redirectGuestToLogin(PATH, sp);
    return null;
  }
  if (!allowed) {
    return (
      <Forbidden subTitle="Tài khoản của bạn không có quyền quản lý chiến dịch." />
    );
  }

  const cursor = param(sp, "cursor");
  const raw = param(sp, "status");
  const status = STATUSES.find((s) => s === raw);
  const filter: CampaignFilter = status ?? "all";
  const list = await listCampaigns(status ? [status] : [], cursor);
  if (list.status === "unauthenticated") {
    redirectGuestToLogin(PATH, sp);
    return null;
  }
  if (list.status === "forbidden") {
    return <Forbidden subTitle={GATEWAY_DENIED} />;
  }
  return (
    <CampaignListView
      canEdit={principal.scopes.includes("campaign.edit")}
      campaigns={list.status === "ok" ? list.campaigns : []}
      nextCursor={list.status === "ok" ? list.nextCursor : ""}
      cursor={cursor}
      trail={trailOf(sp)}
      filter={filter}
      flashSaleDisabled={list.status === "ok" && list.flashSaleDisabled}
      error={list.status === "ok" ? undefined : "unavailable"}
    />
  );
}
