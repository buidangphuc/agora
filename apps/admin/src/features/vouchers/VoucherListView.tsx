import type { VoucherView } from "@/lib/gateway/vouchers";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Card } from "@fe-platform/ui/adapters/Card";
import { Link } from "@fe-platform/ui/adapters/Link";
import { Table } from "@fe-platform/ui/adapters/Table";

import { VoucherDelete } from "./VoucherDelete";
import {
  VoucherStateBadge,
  describeDiscount,
  describeMinSpend,
} from "./VoucherDetails";
import { VoucherRowStop } from "./VoucherRowStop";
import {
  describeUsage,
  formatVnDateTime,
  voucherHref,
} from "./domain/voucherFormat";

export function VoucherListView({
  vouchers,
  nextCursor,
  cursor,
  now,
  error,
  canEdit,
}: {
  vouchers: VoucherView[];
  nextCursor: string;
  cursor: string;
  now: Date;
  error?: "unavailable";
  canEdit: boolean;
}) {
  return (
    <div className="flex flex-col gap-6 md:gap-8">
      <header className="flex flex-col gap-4 sm:flex-row sm:items-end sm:justify-between">
        <div className="flex min-w-0 flex-col gap-2">
          <h1 className="text-2xl font-semibold tracking-tight text-text-primary md:text-3xl">
            Voucher sàn
          </h1>
          <p className="text-base text-text-secondary">
            Voucher áp dụng cho mọi người mua trên toàn sàn.
          </p>
        </div>
        {canEdit ? (
          <Link
            href="/admin/vouchers/new"
            variant="primary"
            size="md"
            fullWidth="mobile"
          >
            Tạo voucher sàn
          </Link>
        ) : null}
      </header>

      {error ? (
        <Alert
          type="error"
          title="Không tải được danh sách voucher"
          description="Dịch vụ khuyến mãi đang tạm ngưng hoặc không phản hồi. Vui lòng tải lại trang sau."
        />
      ) : (
        <Card>
          <Table<VoucherView>
            caption="Danh sách voucher sàn"
            dataSource={vouchers}
            rowKey="id"
            emptyText="Chưa có voucher sàn nào"
            rowProps={() => ({ "data-testid": "voucher-row" })}
            columns={[
              {
                key: "code",
                title: "Mã",
                render: (v) => <Link href={voucherHref(v.code)}>{v.code}</Link>,
              },
              {
                key: "discount",
                title: "Mức giảm",
                render: (v) => describeDiscount(v),
              },
              {
                key: "minSpend",
                title: "Đơn tối thiểu",
                hideBelow: "md",
                render: (v) => describeMinSpend(v.minSpend),
              },
              {
                key: "usage",
                title: "Đã dùng",
                hideBelow: "sm",
                render: (v) => describeUsage(v),
              },
              {
                key: "endsAt",
                title: "Kết thúc",
                hideBelow: "md",
                render: (v) => formatVnDateTime(v.endsAt),
              },
              {
                key: "state",
                title: "Trạng thái",
                render: (v) => <VoucherStateBadge voucher={v} now={now} />,
              },
              ...(canEdit
                ? [
                    {
                      key: "actions" as const,
                      title: "Thao tác",
                      render: (v: VoucherView) => (
                        <div className="flex flex-wrap gap-2">
                          <VoucherRowStop voucher={v} />
                          <VoucherDelete voucher={v} now={now} />
                        </div>
                      ),
                    },
                  ]
                : []),
            ]}
          />
        </Card>
      )}

      {cursor || nextCursor ? (
        <div className="flex flex-wrap gap-3">
          {cursor ? (
            <Link href="/admin/vouchers" variant="outline" size="sm">
              Trang đầu
            </Link>
          ) : null}
          {nextCursor ? (
            <Link
              href={`/admin/vouchers?cursor=${encodeURIComponent(nextCursor)}`}
              variant="outline"
              size="sm"
            >
              Trang sau
            </Link>
          ) : null}
        </div>
      ) : null}
    </div>
  );
}
