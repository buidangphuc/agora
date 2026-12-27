import { formatVnMinutes } from "@/domain/dateTime";
import type { StaffGroupView, StaffMemberView } from "@/lib/gateway/staff";
import { LinkButton } from "@fe-platform/ui/adapters/LinkButton";
import { Table, type TableColumn } from "@fe-platform/ui/adapters/Table";

import { StaffGroupsForm } from "./StaffGroupsForm";

const STATUS_LABELS: Record<StaffMemberView["status"], string> = {
  active: "Hoạt động",
  restricted: "Hạn chế",
  suspended: "Tạm khóa",
  banned: "Cấm",
  deleted: "Đã xóa",
  unknown: "Không rõ",
};

export function StaffListView({
  members,
  groups,
  nextCursor,
}: {
  members: StaffMemberView[];
  groups: StaffGroupView[];
  nextCursor: string;
}) {
  const columns: TableColumn<StaffMemberView>[] = [
    {
      key: "name",
      title: "Nhân viên",
      render: (m) => `${m.displayName} (${m.loginHint})`,
    },
    {
      key: "groups",
      title: "Nhóm",
      render: (m) => m.groups.map((g) => g.name).join(", ") || "Chưa có nhóm",
    },
    {
      key: "status",
      title: "Trạng thái",
      render: (m) => STATUS_LABELS[m.status],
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
      render: (m) => (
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
      <Table
        caption="Danh sách nhân viên"
        columns={columns}
        dataSource={members}
        rowKey="userId"
        emptyText="Chưa có nhân viên."
      />
      {nextCursor ? (
        <LinkButton
          href={`/admin/staff?cursor=${encodeURIComponent(nextCursor)}`}
        >
          Trang sau
        </LinkButton>
      ) : null}
    </div>
  );
}
