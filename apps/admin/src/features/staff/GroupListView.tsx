import { STAFF_PERMISSIONS } from "@/domain/staffPermissions";
import type { StaffGroupView } from "@/lib/gateway/staff";
import { Link } from "@fe-platform/ui/adapters/Link";
import { Table, type TableColumn } from "@fe-platform/ui/adapters/Table";

const labelOf = (name: string) =>
  STAFF_PERMISSIONS.find((p) => p.name === name)?.label ??
  `${name} (không còn dùng)`;

export function GroupListView({ groups }: { groups: StaffGroupView[] }) {
  const columns: TableColumn<StaffGroupView>[] = [
    {
      key: "name",
      title: "Nhóm",
      render: (g) => (
        <Link href={`/admin/staff/groups/${encodeURIComponent(g.id)}`}>
          {g.name}
        </Link>
      ),
    },
    { key: "description", title: "Mô tả", dataIndex: "description" },
    {
      key: "permissions",
      title: "Quyền",
      render: (g) => g.permissions.map(labelOf).join(", "),
    },
    { key: "members", title: "Số người", dataIndex: "memberCount" },
  ];
  return (
    <Table
      caption="Danh sách nhóm quyền"
      columns={columns}
      dataSource={groups}
      rowKey="id"
      emptyText="Chưa có nhóm quyền."
    />
  );
}
