import type { Trail } from "@/domain/cursorTrail";
import { labelOf } from "@/domain/labels";
import { shopMeaning } from "@/domain/statusMeaning";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Card } from "@fe-platform/ui/adapters/Card";
import { Input } from "@fe-platform/ui/adapters/Input";
import { Link } from "@fe-platform/ui/adapters/Link";
import { PageHeader } from "@fe-platform/ui/adapters/PageHeader";
import { Pagination } from "@fe-platform/ui/adapters/Pagination";
import { Select } from "@fe-platform/ui/adapters/Select";
import { StatusTag } from "@fe-platform/ui/adapters/StatusTag";
import { Table } from "@fe-platform/ui/adapters/Table";

import type { ShopFilters, ShopRow } from "@/lib/gateway/shops";

import { ShopRowControls } from "./ShopRowControls";
import {
  SHOPS_PATH,
  SHOP_STATUS_FILTERS,
  shopsHref,
} from "./domain/shopParams";

export function ShopsView({
  rows,
  provinces,
  nextCursor,
  filters,
  canSuspend,
  trail,
}: {
  rows: ShopRow[];
  provinces: Record<number, string>;
  nextCursor: string;
  filters: ShopFilters;
  canSuspend: boolean;
  trail?: Trail;
}) {
  return (
    <div className="mx-auto max-w-6xl space-y-4 p-6">
      <PageHeader app="work" title="Cửa hàng" />
      <form
        key={shopsHref(filters)}
        method="get"
        action={SHOPS_PATH}
        className="grid grid-cols-1 gap-3 md:grid-cols-3"
      >
        <Input
          label="Tên hoặc đường dẫn"
          name="q"
          defaultValue={filters.query}
        />
        <Input
          label="Mã chủ shop"
          name="owner"
          defaultValue={filters.ownerId}
        />
        <Select
          label="Trạng thái"
          name="status"
          defaultValue={filters.status}
          options={[
            { value: "", label: "Tất cả" },
            ...SHOP_STATUS_FILTERS.map((value) => ({
              value,
              label: labelOf("shopStatus", value),
            })),
          ]}
        />
        <div className="flex items-end gap-3">
          <Button type="submit">Lọc</Button>
          <Link href={SHOPS_PATH} variant="subtle">
            Xóa bộ lọc
          </Link>
        </div>
      </form>
      <Card>
        <Table<ShopRow>
          caption="Danh sách cửa hàng"
          dataSource={rows}
          rowKey="shopId"
          emptyText="Không có cửa hàng nào"
          columns={[
            { key: "name", title: "Tên", render: (s) => s.name },
            {
              key: "slug",
              title: "Đường dẫn",
              hideBelow: "md",
              render: (s) => s.slug,
            },
            {
              key: "owner",
              title: "Chủ shop",
              hideBelow: "md",
              render: (s) => <span className="font-mono">{s.ownerId}</span>,
            },
            {
              key: "province",
              title: "Tỉnh thành",
              hideBelow: "sm",
              render: (s) => provinces[s.province] ?? "—",
            },
            {
              key: "status",
              title: "Trạng thái",
              render: (s) => (
                <StatusTag meaning={shopMeaning(s.status)}>
                  {labelOf("shopStatus", s.status)}
                </StatusTag>
              ),
            },
            {
              key: "reason",
              title: "Lý do tạm dừng",
              render: (s) => s.suspendReason,
            },
            ...(canSuspend
              ? [
                  {
                    key: "actions",
                    title: "Thao tác",
                    render: (s: ShopRow) =>
                      s.status ? (
                        <ShopRowControls
                          shopId={s.shopId}
                          name={s.name}
                          suspended={s.status === "suspended"}
                        />
                      ) : null,
                  },
                ]
              : []),
          ]}
        />
      </Card>
      <Pagination
        pathname={SHOPS_PATH}
        params={{
          q: filters.query || undefined,
          owner: filters.ownerId || undefined,
          status: filters.status || undefined,
          cursor: filters.cursor,
          ...trail,
        }}
        nextCursor={nextCursor}
      />
    </div>
  );
}
