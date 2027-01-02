import { labelOf } from "@/domain/labels";
import { ReadFailure } from "@/features/undos/ReadFailure";
import type { PlanView } from "@/lib/gateway/campaigns";
import { formatMoney } from "@fe-platform/ui";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { PageHeader } from "@fe-platform/ui/adapters/PageHeader";
import { Table } from "@fe-platform/ui/adapters/Table";

export function PlansView({
  plans,
  error,
}: {
  plans: PlanView[];
  error?: "unavailable";
}) {
  return (
    <div className="space-y-6">
      <PageHeader app="work" title="Gói đăng ký người bán" />
      <Alert
        type="info"
        data-testid="plans-gap"
        description="Chỉ xem. Danh mục gói do dịch vụ khuyến mãi quản lý; hệ thống chưa có chức năng tạo hay sửa gói."
      />
      {error ? (
        <ReadFailure text="Không tải được danh sách gói đăng ký. Vui lòng thử lại sau." />
      ) : (
        <Table<PlanView>
          caption="Gói đăng ký người bán"
          rowKey="id"
          dataSource={plans}
          emptyText="Chưa có gói đăng ký nào."
          rowProps={() => ({ "data-testid": "plans-row" })}
          columns={[
            {
              key: "tier",
              title: "Gói",
              render: (p) => labelOf("planTier", p.tier),
            },
            {
              key: "price",
              title: "Giá mỗi kỳ",
              align: "right",
              render: (p) => formatMoney(p.price),
            },
            {
              key: "features",
              title: "Quyền lợi",
              render: (p) =>
                p.features.length > 0 ? (
                  <ul className="list-disc pl-4">
                    {p.features.map((f) => (
                      <li key={f}>{f}</li>
                    ))}
                  </ul>
                ) : (
                  "Không có"
                ),
            },
            { key: "id", title: "Mã gói", dataIndex: "id", hideBelow: "md" },
          ]}
        />
      )}
    </div>
  );
}
