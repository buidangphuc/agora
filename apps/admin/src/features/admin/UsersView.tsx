import { useState } from "react";

import type { Trail } from "@/domain/cursorTrail";
import { customerHref } from "@/domain/customer";
import { formatVnMinutes } from "@/domain/dateTime";
import { accountMeaning } from "@/domain/statusMeaning";
import { ReadFailure } from "@/features/undos/ReadFailure";
import type { AdminUserView, UserStatusName } from "@/lib/gateway/users";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Input } from "@fe-platform/ui/adapters/Input";
import { Link } from "@fe-platform/ui/adapters/Link";
import { PageHeader } from "@fe-platform/ui/adapters/PageHeader";
import { Pagination } from "@fe-platform/ui/adapters/Pagination";
import { Select } from "@fe-platform/ui/adapters/Select";
import { StatusTag } from "@fe-platform/ui/adapters/StatusTag";
import { Table } from "@fe-platform/ui/adapters/Table";

import { CALLER_STATUS_REASONS, statusReasonText } from "./domain/codeLabels";
import type { UserFilters } from "./domain/userFilters";
import { userStatusText } from "./domain/userStatusLabel";

const STATUS_ORDER: UserStatusName[] = [
  "active",
  "restricted",
  "suspended",
  "banned",
];
const inputClass =
  "w-full rounded-md border border-border-strong bg-surface-card px-3 py-1.5 text-sm text-text-primary";

function RowForm({
  userId,
  onSetStatus,
}: {
  userId: string;
  onSetStatus: (fd: FormData) => Promise<void>;
}) {
  const [banning, setBanning] = useState(false);
  const id = (n: string) => `users-${userId}-${n}`;
  return (
    <form
      data-testid="users-status-form"
      className="flex flex-col gap-2"
      action={onSetStatus}
      onReset={() => setBanning(false)}
    >
      <input type="hidden" name="userId" value={userId} />
      <label htmlFor={id("status")} className="text-xs text-text-secondary">
        Trạng thái mới
      </label>
      <select
        id={id("status")}
        name="status"
        className={inputClass}
        aria-describedby={banning ? id("ban-warning") : undefined}
        onChange={(e) => setBanning(e.target.value === "banned")}
      >
        {STATUS_ORDER.map((s) => (
          <option key={s} value={s}>
            {userStatusText(s)}
          </option>
        ))}
      </select>
      {banning ? (
        <p id={id("ban-warning")} className="text-xs text-text-primary">
          Cấm sẽ hủy mọi đơn chưa giao của người bán này và hoàn tiền các đơn đã
          thanh toán. Bỏ cấm không khôi phục đơn đã hủy.
        </p>
      ) : null}
      <label htmlFor={id("reason")} className="text-xs text-text-secondary">
        Mã lý do
      </label>
      <select id={id("reason")} name="reason" className={inputClass}>
        <option value="">Chọn lý do</option>
        {CALLER_STATUS_REASONS.map((r) => (
          <option key={r} value={r}>
            {statusReasonText(r)}
          </option>
        ))}
      </select>
      <label htmlFor={id("until")} className="text-xs text-text-secondary">
        Tạm khóa đến
      </label>
      <input
        id={id("until")}
        name="until"
        type="datetime-local"
        className={inputClass}
      />
      <label htmlFor={id("note")} className="text-xs text-text-secondary">
        Ghi chú (tối đa 500 ký tự)
      </label>
      <textarea
        id={id("note")}
        name="note"
        maxLength={500}
        className={inputClass}
      />
      <button
        type="submit"
        className="rounded-md bg-action-primary px-3 py-1.5 text-sm text-text-inverse hover:bg-action-primary-hover"
      >
        Cập nhật trạng thái
      </button>
    </form>
  );
}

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
  onSetStatus: (fd: FormData) => Promise<void>;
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
    <div className="mx-auto max-w-6xl p-6">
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
                    <RowForm userId={u.id} onSetStatus={onSetStatus} />
                  ),
              },
            ]}
          />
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
