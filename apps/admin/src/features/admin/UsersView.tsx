import { useState } from "react";

import { formatVnMinutes } from "@/domain/dateTime";
import type {
  AccountStatusName,
  AdminUserView,
  UserStatusName,
} from "@/lib/gateway/users";
import { Link } from "@fe-platform/ui/adapters/Link";

import type { UserFilters } from "./domain/userFilters";

const STATUS_LABEL: Record<AccountStatusName, string> = {
  active: "Hoạt động",
  restricted: "Hạn chế",
  suspended: "Tạm khóa",
  banned: "Cấm",
  deleted: "Đã xóa",
  unknown: "Không xác định",
};
const STATUS_ORDER: UserStatusName[] = [
  "active",
  "restricted",
  "suspended",
  "banned",
];
const REASONS: [string, string][] = [
  ["policy_violation", "Vi phạm chính sách"],
  ["fraud", "Gian lận"],
  ["counterfeit", "Hàng giả"],
  ["abuse", "Lạm dụng"],
  ["scam", "Lừa đảo"],
  ["spam", "Spam"],
  ["other", "Khác"],
];

function nextHref(filters: UserFilters, cursor: string): string {
  const q = new URLSearchParams();
  if (filters.query) q.set("query", filters.query);
  if (filters.status) q.set("status", filters.status);
  q.set("cursor", cursor);
  return `/admin/users?${q.toString()}`;
}

const inputClass =
  "w-full rounded-md border border-border-strong bg-surface-card px-3 py-1.5 text-sm text-text-primary";

const HEADERS = [
  "Tên hiển thị",
  "Đăng nhập",
  "ID",
  "Vai trò",
  "Trạng thái",
  "Lý do",
  "Hết hạn lúc",
  "Thao tác",
];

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
            {STATUS_LABEL[s]}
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
        {REASONS.map(([r, label]) => (
          <option key={r} value={r}>
            {label}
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
      <h1 className="text-2xl font-bold text-text-primary">
        Quản lý người dùng
      </h1>

      <form
        data-testid="users-search"
        method="get"
        action="/admin/users"
        className="mt-4 grid grid-cols-1 gap-3 md:grid-cols-3"
      >
        <div className="flex flex-col gap-1">
          <label htmlFor="users-query" className="text-xs text-text-secondary">
            Số điện thoại, email, tên hiển thị hoặc ID
          </label>
          <input
            id="users-query"
            name="query"
            type="text"
            defaultValue={filters.query}
            className={inputClass}
          />
        </div>
        <div className="flex flex-col gap-1">
          <label
            htmlFor="users-filter-status"
            className="text-xs text-text-secondary"
          >
            Trạng thái
          </label>
          <select
            id="users-filter-status"
            name="status"
            defaultValue={filters.status ?? ""}
            className={inputClass}
          >
            <option value="">Tất cả</option>
            {STATUS_ORDER.map((s) => (
              <option key={s} value={s}>
                {STATUS_LABEL[s]}
              </option>
            ))}
          </select>
        </div>
        <div className="flex items-end">
          <button
            type="submit"
            className="rounded-md bg-action-primary px-4 py-2 text-sm text-text-inverse hover:bg-action-primary-hover"
          >
            Tìm
          </button>
          <span className="ml-3 px-2 py-2 text-sm">
            <Link href="/admin/users">Xóa bộ lọc</Link>
          </span>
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

      {error ? (
        <div
          role="alert"
          className="mt-4 rounded-md border border-border-strong bg-surface-muted p-3 text-sm text-text-primary"
        >
          Không tải được danh sách người dùng. Vui lòng thử lại sau.
        </div>
      ) : users.length === 0 ? (
        <p className="mt-4 text-sm text-text-secondary">
          Không tìm thấy người dùng nào
        </p>
      ) : (
        <table className="mt-4 w-full text-left text-sm">
          <thead>
            <tr>
              {HEADERS.map((h) => (
                <th key={h} scope="col" className="p-2">
                  {h}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {users.map((u) => (
              <tr key={u.id} data-testid="users-row" className="align-top">
                <td className="p-2">
                  {canLinkStaff && isWorkAccount(u) ? (
                    <Link href={`/admin/staff/${encodeURIComponent(u.id)}`}>
                      {u.displayName}
                    </Link>
                  ) : (
                    u.displayName
                  )}
                </td>
                <td className="p-2">{u.loginHint}</td>
                <td className="p-2">{u.id}</td>
                <td className="p-2">{u.roles.join(", ")}</td>
                <td className="p-2">{STATUS_LABEL[u.status]}</td>
                <td className="p-2">{u.statusReason}</td>
                <td className="p-2">{formatVnMinutes(u.statusUntil)}</td>
                <td className="p-2">
                  {!canSetStatus ||
                  u.id === selfId ||
                  isWorkAccount(u) ||
                  u.status === "deleted" ||
                  u.status === "unknown" ? null : (
                    <RowForm userId={u.id} onSetStatus={onSetStatus} />
                  )}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}

      {nextCursor ? (
        <span className="mt-4 inline-block text-sm text-text-secondary">
          <Link href={nextHref(filters, nextCursor)} variant="subtle">
            Trang sau
          </Link>
        </span>
      ) : null}
    </div>
  );
}
