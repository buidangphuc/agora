import type { Metadata } from "next";

import { StaffDetailView } from "@/features/staff/StaffDetailView";
import { StaffRefusal } from "@/features/staff/StaffRefusal";
import { requirePermission } from "@/lib/gateway/permission";
import { getToken } from "@/lib/gateway/session";
import { getStaff, listStaffGroups } from "@/lib/gateway/staff";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";
import { Link } from "@fe-platform/ui/adapters/Link";
import { LinkButton } from "@fe-platform/ui/adapters/LinkButton";
import { PageHeader } from "@fe-platform/ui/adapters/PageHeader";
import { Result } from "@fe-platform/ui/adapters/Result";

export const metadata: Metadata = {
  title: "Chi tiết nhân viên",
  description: "Nhóm quyền và trạng thái của một người.",
  referrer: "no-referrer",
};

export const dynamic = "force-dynamic";

const MAX_ID = 64;

export default async function StaffDetailPage({
  params,
}: {
  params: Promise<{ userId: string }>;
}) {
  const { userId } = await params;
  const path = `/admin/staff/${encodeURIComponent(userId)}`;
  const { principal, allowed } = requirePermission("staff.manage");
  if (!principal || !getToken()) {
    redirectGuestToLogin(path);
    return null;
  }
  if (!allowed) return <StaffRefusal title="Nhân viên" forbidden />;

  const notFound = (
    <Result
      status="404"
      title="Không tìm thấy nhân viên"
      extra={
        <LinkButton href="/admin/staff">Về danh sách nhân viên</LinkButton>
      }
    />
  );
  if (userId.length > MAX_ID) return notFound;
  const [staff, groups] = await Promise.all([
    getStaff(userId),
    listStaffGroups(),
  ]);
  if (
    staff.status === "unauthenticated" ||
    groups.status === "unauthenticated"
  ) {
    redirectGuestToLogin(path);
    return null;
  }
  if (staff.status === "not_found" || staff.status === "invalid") {
    return notFound;
  }
  if (staff.status !== "ok" || groups.status !== "ok") {
    return (
      <StaffRefusal
        title="Nhân viên"
        forbidden={
          staff.status === "forbidden" || groups.status === "forbidden"
        }
      />
    );
  }
  return (
    <section className="flex flex-col gap-6">
      <PageHeader
        app="work"
        back={{ href: "/admin/staff", label: "Về danh sách nhân viên" }}
        title={staff.member.displayName}
      />
      <StaffDetailView
        member={staff.member}
        groups={groups.groups}
        selfId={principal.id}
      />
    </section>
  );
}
