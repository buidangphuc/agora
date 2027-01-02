import type { Metadata } from "next";

import { CreateGroupForm } from "@/features/staff/CreateGroupForm";
import { GroupListView } from "@/features/staff/GroupListView";
import { StaffRefusal } from "@/features/staff/StaffRefusal";
import { requirePermission } from "@/lib/gateway/permission";
import { getToken } from "@/lib/gateway/session";
import { listStaffGroups } from "@/lib/gateway/staff";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";
import { PageHeader } from "@fe-platform/ui/adapters/PageHeader";

export const metadata: Metadata = {
  title: "Nhóm quyền",
  description: "Tạo nhóm quyền cho nhân viên.",
  referrer: "no-referrer",
};

export const dynamic = "force-dynamic";

export default async function StaffGroupsPage() {
  const { principal, allowed } = requirePermission("staff.manage");
  if (!principal || !getToken()) {
    redirectGuestToLogin("/admin/staff/groups");
    return null;
  }
  if (!allowed) return <StaffRefusal title="Nhóm quyền" forbidden />;

  const result = await listStaffGroups();
  if (result.status === "unauthenticated") {
    redirectGuestToLogin("/admin/staff/groups");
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
  return (
    <section className="flex flex-col gap-6">
      <PageHeader app="work" title="Nhóm quyền" />
      <CreateGroupForm />
      <GroupListView groups={result.groups} />
    </section>
  );
}
