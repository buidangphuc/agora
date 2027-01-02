import type { Trail } from "@/domain/cursorTrail";
import { formatVnMinutes } from "@/domain/dateTime";
import { accountMeaning } from "@/domain/statusMeaning";
import type { StaffGroupView, StaffMemberView } from "@/lib/gateway/staff";
import { Card } from "@fe-platform/ui/adapters/Card";
import { Link } from "@fe-platform/ui/adapters/Link";
import { Pagination } from "@fe-platform/ui/adapters/Pagination";
import { StatusTag } from "@fe-platform/ui/adapters/StatusTag";
import { Table, type TableColumn } from "@fe-platform/ui/adapters/Table";

import { StaffGroupsForm } from "./StaffGroupsForm";
import { statusLabel } from "./domain/statusLabel";

export function StaffListView({
  members,
  groups,
  nextCursor,
  cursor = "",
  trail,
}: {
  members: StaffMemberView[];
  groups: StaffGroupView[];
  nextCursor: string;
  cursor?: string;
  trail?: Trail;
}) {
  const columns: TableColumn<StaffMemberView>[] = [
    {
      key: "name",
      title: "Nhân viên",
      render: (m) => (
        <Link href={`/admin/staff/${encodeURIComponent(m.userId)}`}>
          {`${m.displayName} (${m.loginHint})`}
        </Link>
      ),
    },
    {
      key: "groups",
      title: "Nhóm",
      render: (m) => m.groups.map((g) => g.name).join(", ") || "Chưa có nhóm",
    },
    {
      key: "status",
      title: "Trạng thái",
      render: (m) => (
        <StatusTag
          meaning={m.employmentEnded ? "stopped" : accountMeaning(m.status)}
        >
          {statusLabel(m)}
        </StatusTag>
      ),
    },
    {
      key: "lastLogin",
      title: "Đăng nhập gần nhất",
      render: (m) =>
        m.lastLoginAt ? formatVnMinutes(m.lastLoginAt) : "Chưa đăng nhập",
    },
    {
      key: "actions",
      title: "Thao tác",
      render: (m) =>
        m.isOwner || m.employmentEnded ? null : (
          <StaffGroupsForm
            userId={m.userId}
            memberName={m.displayName}
            current={m.groups}
            groups={groups}
          />
        ),
    },
  ];
  return (
    <div className="flex flex-col gap-4">
      <Card>
        <Table
          caption="Danh sách nhân viên"
          columns={columns}
          dataSource={members}
          rowKey="userId"
          emptyText="Chưa có nhân viên."
        />
      </Card>
      <Pagination
        pathname={"/admin/staff"}
        params={{ cursor, ...trail }}
        nextCursor={nextCursor}
      />
    </div>
  );
}
