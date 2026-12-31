import { labelOf } from "@/domain/labels";
import { Card } from "@fe-platform/ui/adapters/Card";
import { Descriptions } from "@fe-platform/ui/adapters/Descriptions";
import { Link } from "@fe-platform/ui/adapters/Link";

import { formatPrice } from "@/components/ui/format";
import { formatVnMinutes } from "@/domain/dateTime";
import { statusReasonText } from "@/features/admin/domain/codeLabels";
import { listHref, orderHref } from "@/features/orders/domain/orderFilters";
import { orderStatusLabel } from "@/features/orders/domain/orderLabels";
import type { ViewDispute } from "@/lib/gateway/disputes";
import type { StaffOrderRow } from "@/lib/gateway/orders";
import type { AdminUserView } from "@/lib/gateway/users";

import { userStatusText } from "./domain/userStatusLabel";

export type Part<T> = T | "forbidden" | "unavailable";

export interface Rows<T> {
  rows: T[];
  more: boolean;
}

function Section({
  title,
  part,
  children,
}: {
  title: string;
  part: unknown;
  children: React.ReactNode;
}) {
  return (
    <section className="space-y-2">
      <h2 className="text-lg font-semibold text-text-primary">{title}</h2>
      {part === "unavailable" || part === "forbidden" ? (
        <p role="alert" className="text-sm text-text-secondary">
          {part === "forbidden"
            ? "Bạn không có quyền xem phần này."
            : "Không tải được phần này. Vui lòng thử lại sau."}
        </p>
      ) : (
        children
      )}
    </section>
  );
}

const Empty = ({ children }: { children: string }) => (
  <p className="text-sm text-text-secondary">{children}</p>
);

export function CustomerView({
  userId,
  account,
  orders,
  disputes,
}: {
  userId: string;
  account?: Part<AdminUserView | null>;
  orders?: Part<Rows<StaffOrderRow>>;
  disputes?: Part<Rows<ViewDispute>>;
}) {
  const person = typeof account === "object" ? account : null;
  return (
    <div className="mx-auto max-w-6xl space-y-6 p-6">
      <h1 className="text-2xl font-bold text-text-primary">
        Khách hàng {person?.displayName || userId}
      </h1>
      {account === undefined ? null : (
        <Section title="Tài khoản" part={account}>
          {person ? (
            <Card>
              <Descriptions
                items={[
                  { key: "id", label: "ID", children: person.id },
                  {
                    key: "login",
                    label: "Đăng nhập",
                    children: person.loginHint,
                  },
                  {
                    key: "roles",
                    label: "Vai trò",
                    children: person.roles.join(", "),
                  },
                  {
                    key: "status",
                    label: "Trạng thái",
                    children: userStatusText(person.status),
                  },
                  {
                    key: "reason",
                    label: "Lý do",
                    children: statusReasonText(person.statusReason),
                  },
                  {
                    key: "until",
                    label: "Hết hạn lúc",
                    children: formatVnMinutes(person.statusUntil),
                  },
                ]}
              />
            </Card>
          ) : (
            <Empty>Không tìm thấy tài khoản này.</Empty>
          )}
        </Section>
      )}
      {orders === undefined ? null : (
        <Section title="Đơn đã mua" part={orders}>
          {typeof orders === "string" ? null : orders.rows.length === 0 ? (
            <Empty>Không có đơn hàng nào.</Empty>
          ) : (
            <ul className="space-y-1 text-sm">
              {orders.rows.map((o) => (
                <li key={o.id} className="flex flex-wrap gap-x-4">
                  <Link href={orderHref(o.id)}>{o.id}</Link>
                  <span>{orderStatusLabel(o.status)}</span>
                  <span>{formatPrice(o.totalAmount)}</span>
                  <span>{formatVnMinutes(o.createdAt)}</span>
                </li>
              ))}
            </ul>
          )}
          {typeof orders !== "string" && orders.more ? (
            <Link href={listHref("/admin/orders", { buyer_id: userId })}>
              Xem tất cả đơn
            </Link>
          ) : null}
        </Section>
      )}
      {disputes === undefined ? null : (
        <Section title="Khiếu nại liên quan" part={disputes}>
          {typeof disputes === "string" ? null : disputes.rows.length === 0 ? (
            <Empty>Không có khiếu nại nào.</Empty>
          ) : (
            <ul className="space-y-1 text-sm">
              {disputes.rows.map((d) => (
                <li key={d.id} className="flex flex-wrap gap-x-4">
                  <Link
                    href={`/admin/disputes?dispute=${encodeURIComponent(d.id)}`}
                  >
                    {d.reason}
                  </Link>
                  <span>
                    {d.claimantId === userId
                      ? "Người khiếu nại"
                      : "Bên bị khiếu nại"}
                  </span>
                  <span>{labelOf("disputeStatus", d.status)}</span>
                  <span>{formatVnMinutes(d.createdAt)}</span>
                </li>
              ))}
            </ul>
          )}
          {typeof disputes !== "string" && disputes.more ? (
            <Empty>Còn khiếu nại chưa hiển thị ở đây.</Empty>
          ) : null}
        </Section>
      )}
    </div>
  );
}
