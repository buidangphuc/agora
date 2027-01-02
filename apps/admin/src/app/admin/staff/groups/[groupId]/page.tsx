import type { Metadata } from "next";

import { EditGroupForm } from "@/features/staff/EditGroupForm";
import { StaffRefusal } from "@/features/staff/StaffRefusal";
import { requirePermission } from "@/lib/gateway/permission";
import { getToken } from "@/lib/gateway/session";
import { listStaffGroups } from "@/lib/gateway/staff";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";
import { Link } from "@fe-platform/ui/adapters/Link";
import { LinkButton } from "@fe-platform/ui/adapters/LinkButton";
import { PageHeader } from "@fe-platform/ui/adapters/PageHeader";
import { Result } from "@fe-platform/ui/adapters/Result";

export const metadata: Metadata = {
  title: "Chi tiết nhóm quyền",
  description: "Đổi hoặc lưu trữ một nhóm quyền.",
  referrer: "no-referrer",
};

export const dynamic = "force-dynamic";

export default async function StaffGroupPage({
  params,
}: {
  params: Promise<{ groupId: string }>;
}) {
  const { groupId } = await params;
  const path = `/admin/staff/groups/${encodeURIComponent(groupId)}`;
  const { principal, allowed } = requirePermission("staff.manage");
  if (!principal || !getToken()) {
    redirectGuestToLogin(path);
    return null;
  }
  if (!allowed) return <StaffRefusal title="Nhóm quyền" forbidden />;

  const result = await listStaffGroups();
  if (result.status === "unauthenticated") {
    redirectGuestToLogin(path);
    return null;
  }
  if (result.status !== "ok") {
    return (
      <StaffRefusal
        title="Nhóm quyền"
        forbidden={result.status === "forbidden"}
      />
    );
  }
  const group = result.groups.find((g) => g.id === groupId);
  if (!group) {
    return (
      <Result
        status="404"
        title="Không tìm thấy nhóm quyền"
        extra={
          <LinkButton href="/admin/staff/groups">
            Về danh sách nhóm quyền
          </LinkButton>
        }
      />
    );
  }
  return (
    <section className="flex flex-col gap-6">
      <PageHeader
        app="work"
        back={{ href: "/admin/staff/groups", label: "Về danh sách nhóm quyền" }}
        title={group.name}
      />
      <EditGroupForm group={group} />
    </section>
  );
}
