import type { Metadata } from "next";
import { redirect } from "next/navigation";

import { ReferralRewardsView } from "@/features/admin/ReferralRewardsView";
import { parseRewardStatus } from "@/features/admin/domain/referralRewardParams";
import { requirePermission } from "@/lib/gateway/permission";
import { listHeldRewards } from "@/lib/gateway/referralRewards";
import { getToken } from "@/lib/gateway/session";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";
import { LinkButton } from "@fe-platform/ui/adapters/LinkButton";
import { Result } from "@fe-platform/ui/adapters/Result";

export const metadata: Metadata = {
  title: "Thưởng giới thiệu",
  description: "Thưởng giới thiệu đang chờ xử lý.",
  referrer: "no-referrer",
};

export const dynamic = "force-dynamic";

const MAX_CURSOR = 256;

function Forbidden({ subTitle }: { subTitle: string }) {
  return (
    <Result
      status="403"
      title="Cần tài khoản Quản trị"
      subTitle={subTitle}
      extra={<LinkButton href="/">Quay lại trang chủ</LinkButton>}
    />
  );
}

function first(v: string | string[] | undefined): string {
  const s = Array.isArray(v) ? v[0] : v;
  return typeof s === "string" ? s.trim() : "";
}

// The scope decode only gates rendering; the gateway enforces `admin` itself.
export default async function CasesPage({
  searchParams,
}: {
  searchParams: Promise<Record<string, string | string[] | undefined>>;
}) {
  const sp = await searchParams;
  if (first(sp.tab) === "cod") {
    redirect("/admin/cod-flags");
  }
  const { principal, allowed } = requirePermission("admin");
  const token = getToken();
  if (!principal || !token) {
    redirectGuestToLogin("/admin/cases", sp);
    return null;
  }
  if (!allowed) {
    return (
      <Forbidden subTitle="Tài khoản của bạn không có quyền admin để xử lý thưởng giới thiệu." />
    );
  }

  const status = parseRewardStatus(sp.status);
  const result = await listHeldRewards(
    status,
    first(sp.cursor).slice(0, MAX_CURSOR),
  );
  if (result.status === "unauthenticated") {
    redirectGuestToLogin("/admin/cases", sp);
    return null;
  }
  if (result.status === "forbidden") {
    return (
      <Forbidden subTitle="Gateway từ chối quyền admin cho phiên đăng nhập này." />
    );
  }
  if (result.status !== "ok") {
    return (
      <div className="mx-auto max-w-6xl space-y-4 p-6">
        <h1 className="text-2xl font-bold text-text-primary">
          Thưởng giới thiệu
        </h1>
        <p role="alert" className="text-sm text-text-secondary">
          Không tải được danh sách thưởng giới thiệu. Vui lòng thử lại sau.
        </p>
      </div>
    );
  }
  return (
    <ReferralRewardsView
      rows={result.rows}
      nextCursor={result.nextCursor}
      status={status}
      linkUsers={principal.scopes.includes("user.view")}
    />
  );
}
