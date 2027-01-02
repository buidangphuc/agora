import type { Trail } from "@/domain/cursorTrail";
import { customerHref } from "@/domain/customer";
import { formatVnMinutes } from "@/domain/dateTime";
import { accountMeaning } from "@/domain/statusMeaning";
import { ReadFailure } from "@/features/undos/ReadFailure";
import type { AdminUserView, UserStatusName } from "@/lib/gateway/users";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Card } from "@fe-platform/ui/adapters/Card";
import type { ConfirmResult } from "@fe-platform/ui/adapters/ConfirmDialog";
import { Input } from "@fe-platform/ui/adapters/Input";
import { Link } from "@fe-platform/ui/adapters/Link";
import { PageHeader } from "@fe-platform/ui/adapters/PageHeader";
import { Pagination } from "@fe-platform/ui/adapters/Pagination";
import { Select } from "@fe-platform/ui/adapters/Select";
import { StatusTag } from "@fe-platform/ui/adapters/StatusTag";
import { Table } from "@fe-platform/ui/adapters/Table";

import { UserStatusForm } from "./UserStatusForm";
import { statusReasonText } from "./domain/codeLabels";
import type { UserFilters } from "./domain/userFilters";
import { STATUS_ORDER, userStatusText } from "./domain/userStatusLabel";

const isWorkAccount = (u: AdminUserView) =>
  u.roles.includes("admin") || u.roles.includes("staff");

export interface UserFlash {
  ok: boolean;
  text: string;
}

export interface UsersViewProps {
  users: AdminUserView[];
  nextCursor: string;
  trail?: Trail;
  filters: UserFilters;
  selfId: string;
  canSetStatus: boolean;
  canLinkStaff: boolean;
  error?: "unavailable";
  flash: UserFlash | null;
  onSetStatus: (fd: FormData) => Promise<ConfirmResult>;
}

export function UsersView({
  users,
  nextCursor,
  trail,
  filters,
  selfId,
  canSetStatus,
  canLinkStaff,
  error,
  flash,
  onSetStatus,
}: UsersViewProps) {
  return (
    <div>
      <PageHeader app="work" title="Quản lý người dùng" />

      <form
        data-testid="users-search"
        method="get"
        action="/admin/users"
        className="mt-4 grid grid-cols-1 gap-3 md:grid-cols-3"
      >
        <Input
          label="Số điện thoại, email, tên hiển thị hoặc ID"
          name="query"
          defaultValue={filters.query}
        />
        <Select
          label="Trạng thái"
          name="status"
          defaultValue={filters.status ?? ""}
          options={[
            { value: "", label: "Tất cả" },
            ...STATUS_ORDER.map((s) => ({
              value: s,
              label: userStatusText(s),
            })),
          ]}
        />
        <div className="flex items-end gap-3">
          <Button type="submit">Tìm</Button>
          <Link href="/admin/users" variant="subtle">
            Xóa bộ lọc
          </Link>
        </div>
      </form>

      <div data-testid="users-flash" aria-live="polite" className="mt-3">
        {flash ? (
          <p
            role={flash.ok ? "status" : "alert"}
            className="rounded-md border border-border-strong bg-surface-muted p-3 text-sm text-text-primary"
          >
            {flash.text}
          </p>
        ) : null}
      </div>

      <div className="mt-4 space-y-4">
        {error ? (
          <ReadFailure text="Không tải được danh sách người dùng. Vui lòng thử lại sau." />
        ) : (
          <Card>
            <Table<AdminUserView>
              caption="Danh sách người dùng"
              dataSource={users}
              rowKey="id"
              rowProps={() => ({ "data-testid": "users-row" })}
              emptyText="Không tìm thấy người dùng nào"
              columns={[
                {
                  key: "name",
                  title: "Tên hiển thị",
                  render: (u) =>
                    canLinkStaff && isWorkAccount(u) ? (
                      <Link href={`/admin/staff/${encodeURIComponent(u.id)}`}>
                        {u.displayName}
                      </Link>
                    ) : (
                      u.displayName
                    ),
                },
                { key: "login", title: "Đăng nhập", dataIndex: "loginHint" },
                {
                  key: "id",
                  title: "ID",
                  render: (u) => <Link href={customerHref(u.id)}>{u.id}</Link>,
                },
                {
                  key: "roles",
                  title: "Vai trò",
                  render: (u) => u.roles.join(", "),
                },
                {
                  key: "status",
                  title: "Trạng thái",
                  render: (u) => (
                    <StatusTag meaning={accountMeaning(u.status)}>
                      {userStatusText(u.status)}
                    </StatusTag>
                  ),
                },
                {
                  key: "reason",
                  title: "Lý do",
                  render: (u) => statusReasonText(u.statusReason),
                },
                {
                  key: "until",
                  title: "Hết hạn lúc",
                  render: (u) => formatVnMinutes(u.statusUntil),
                },
                {
                  key: "actions",
                  title: "Thao tác",
                  render: (u) =>
                    !canSetStatus ||
                    u.id === selfId ||
                    isWorkAccount(u) ||
                    u.status === "deleted" ||
                    u.status === "unknown" ? null : (
                      <UserStatusForm
                        userId={u.id}
                        name={u.displayName}
                        onSetStatus={onSetStatus}
                      />
                    ),
                },
              ]}
            />
          </Card>
        )}
        <Pagination
          pathname="/admin/users"
          params={{
            ...(filters.query ? { query: filters.query } : {}),
            ...(filters.status ? { status: filters.status } : {}),
            cursor: filters.cursor,
            ...trail,
          }}
          nextCursor={nextCursor}
        />
      </div>
    </div>
  );
}
