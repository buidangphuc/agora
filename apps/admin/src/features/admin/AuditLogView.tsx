import type { Trail } from "@/domain/cursorTrail";
import { formatVnSeconds } from "@/domain/dateTime";
import { ReadFailure } from "@/features/undos/ReadFailure";
import { Card } from "@fe-platform/ui/adapters/Card";
import { Link } from "@fe-platform/ui/adapters/Link";
import { PageHeader } from "@fe-platform/ui/adapters/PageHeader";
import { Pagination } from "@fe-platform/ui/adapters/Pagination";
import { Table, type TableColumn } from "@fe-platform/ui/adapters/Table";
import { AUDIT_ACTIONS, AUDIT_TARGET_TYPES } from "./domain/auditCatalogue";
import type { AuditFilterError, AuditParams } from "./domain/auditFilters";

export interface AuditEventRow {
  id: string;
  actorId: string;
  action: string;
  targetType: string;
  targetId: string;
  createdAt: string;
  metadata: Record<string, string>;
}

export type AuditViewError = "invalid_range" | "unavailable" | AuditFilterError;

const ERROR_TEXT: Record<AuditViewError, string> = {
  invalid_range:
    "Khoảng thời gian không hợp lệ: ngày kết thúc phải sau hoặc trùng ngày bắt đầu.",
  invalid_date: "Ngày không hợp lệ. Vui lòng chọn lại.",
  unknown_filter: "Loại đối tượng hoặc hành động không có trong danh mục.",
  unavailable: "Không tải được nhật ký kiểm toán. Vui lòng thử lại sau.",
};

function formatMetadata(m: Record<string, string>): string {
  return Object.keys(m)
    .sort()
    .map((k) => `${k}=${m[k]}`)
    .join(", ");
}

const KEYS = [
  "target_type",
  "target_id",
  "actor_id",
  "action",
  "from",
  "to",
] as const;

const COLUMNS: TableColumn<AuditEventRow>[] = [
  {
    key: "time",
    title: "Thời gian",
    render: (e) => formatVnSeconds(e.createdAt),
  },
  { key: "actor", title: "Người thực hiện", dataIndex: "actorId" },
  {
    key: "action",
    title: "Hành động",
    render: (e) => (
      <Coded label={AUDIT_ACTIONS.get(e.action)} code={e.action} />
    ),
  },
  {
    key: "target",
    title: "Đối tượng",
    render: (e) => (
      <Coded
        label={AUDIT_TARGET_TYPES.get(e.targetType)}
        code={`${e.targetType}/${e.targetId}`}
      />
    ),
  },
  {
    key: "detail",
    title: "Chi tiết",
    render: (e) => formatMetadata(e.metadata),
  },
];

const inputClass =
  "w-full rounded-md border border-border-strong bg-surface-card px-3 py-1.5 text-sm text-text-primary";

function Field({
  label,
  name,
  type = "text",
  value,
}: {
  label: string;
  name: (typeof KEYS)[number];
  type?: string;
  value?: string;
}) {
  const id = `audit-${name}`;
  return (
    <div className="flex flex-col gap-1">
      <label htmlFor={id} className="text-xs text-text-secondary">
        {label}
      </label>
      <input
        id={id}
        name={name}
        type={type}
        defaultValue={value ?? ""}
        className={inputClass}
      />
    </div>
  );
}

function SelectField({
  label,
  name,
  options,
  value,
}: {
  label: string;
  name: (typeof KEYS)[number];
  options: ReadonlyMap<string, string>;
  value?: string;
}) {
  const id = `audit-${name}`;
  return (
    <div className="flex flex-col gap-1">
      <label htmlFor={id} className="text-xs text-text-secondary">
        {label}
      </label>
      <select
        id={id}
        name={name}
        defaultValue={value ?? ""}
        className={inputClass}
      >
        <option value="">Tất cả</option>
        {[...options].map(([code, text]) => (
          <option key={code} value={code}>
            {text}
          </option>
        ))}
      </select>
    </div>
  );
}

function Coded({ label, code }: { label?: string; code: string }) {
  return (
    <>
      {label ? <span className="block">{label}</span> : null}
      <span className="text-xs text-text-secondary">{code}</span>
    </>
  );
}

export function AuditLogView({
  events,
  nextCursor,
  params,
  error,
  cursor = "",
  trail,
}: {
  events: AuditEventRow[];
  nextCursor: string;
  params: AuditParams;
  error?: AuditViewError;
  cursor?: string;
  trail?: Trail;
}) {
  return (
    <div className="mx-auto max-w-6xl p-6">
      <PageHeader
        app="work"
        title="Nhật ký kiểm toán"
        description="Tra cứu các thao tác quản trị: ai đã làm gì, lên đối tượng nào, vào lúc nào."
      />

      <form
        method="get"
        action="/admin/audit"
        className="mt-4 grid grid-cols-1 gap-3 md:grid-cols-3"
      >
        <SelectField
          label="Loại đối tượng"
          name="target_type"
          options={AUDIT_TARGET_TYPES}
          value={params.target_type}
        />
        <Field label="Mã đối tượng" name="target_id" value={params.target_id} />
        <Field
          label="Người thực hiện (ID)"
          name="actor_id"
          value={params.actor_id}
        />
        <SelectField
          label="Hành động"
          name="action"
          options={AUDIT_ACTIONS}
          value={params.action}
        />
        <Field label="Từ ngày" name="from" type="date" value={params.from} />
        <Field label="Đến ngày" name="to" type="date" value={params.to} />
        <div className="flex items-center gap-3">
          <button
            type="submit"
            className="rounded-md bg-action-primary px-4 py-2 text-sm text-text-inverse hover:bg-action-primary-hover"
          >
            Lọc
          </button>
          <span className="text-sm text-text-secondary">
            <Link href="/admin/audit" variant="subtle">
              Xóa bộ lọc
            </Link>
          </span>
        </div>
      </form>

      {error === "unavailable" ? (
        <div className="mt-4">
          <ReadFailure text={ERROR_TEXT.unavailable} />
        </div>
      ) : error ? (
        <div
          role="alert"
          className="mt-4 rounded-md border border-border-strong bg-surface-muted p-3 text-sm text-text-primary"
        >
          <p>{ERROR_TEXT[error]}</p>
        </div>
      ) : events.length === 0 ? (
        <p className="mt-6 text-sm text-text-secondary">Không có sự kiện nào</p>
      ) : (
        <>
          <Card>
            <Table<AuditEventRow>
              caption="Nhật ký kiểm toán"
              columns={COLUMNS}
              dataSource={events}
              rowKey="id"
            />
          </Card>
        </>
      )}
      {error ? null : (
        <Pagination
          pathname="/admin/audit"
          params={{
            ...Object.fromEntries(KEYS.map((k) => [k, params[k] || undefined])),
            cursor,
            ...trail,
          }}
          nextCursor={nextCursor}
        />
      )}
    </div>
  );
}
