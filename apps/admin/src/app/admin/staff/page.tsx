import { trailOf } from "@/domain/cursorTrail";
import type { Metadata } from "next";

import { CreateStaffForm } from "@/features/staff/CreateStaffForm";
import { StaffListView } from "@/features/staff/StaffListView";
import { StaffRefusal } from "@/features/staff/StaffRefusal";
import { requirePermission } from "@/lib/gateway/permission";
import { getToken } from "@/lib/gateway/session";
import { listStaff, listStaffGroups } from "@/lib/gateway/staff";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";
import { PageHeader } from "@fe-platform/ui/adapters/PageHeader";

export const metadata: Metadata = {
  title: "Nhân viên",
  description: "Thêm nhân viên và gán nhóm quyền.",
  referrer: "no-referrer",
};

export const dynamic = "force-dynamic";

type SearchParams = Record<string, string | string[] | undefined>;

const MAX_CURSOR = 512;

export default async function StaffPage({
  searchParams,
}: {
  searchParams: Promise<SearchParams>;
}) {
  const sp = await searchParams;
  const { principal, allowed } = requirePermission("staff.manage");
  if (!principal || !getToken()) {
    redirectGuestToLogin("/admin/staff", sp);
    return null;
  }
  if (!allowed) return <StaffRefusal title="Nhân viên" forbidden />;

  const raw = Array.isArray(sp.cursor) ? sp.cursor[0] : sp.cursor;
  const cursor = raw && raw.length <= MAX_CURSOR ? raw : "";
  const [staff, groups] = await Promise.all([
    listStaff(cursor),
    listStaffGroups(),
  ]);
  if (
    staff.status === "unauthenticated" ||
    groups.status === "unauthenticated"
  ) {
    redirectGuestToLogin("/admin/staff", sp);
    return null;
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
      <PageHeader app="work" title="Nhân viên" />
      <CreateStaffForm groups={groups.groups} />
      <StaffListView
        members={staff.members}
        groups={groups.groups}
        nextCursor={staff.nextCursor}
        cursor={cursor}
        trail={trailOf(sp)}
      />
    </section>
  );
}
