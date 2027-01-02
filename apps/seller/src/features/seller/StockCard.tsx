import { formatDateTime, formatNumericDate } from "@/domain/dateTime";
import type { ViewStockRow } from "@/lib/gateway/analytics";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from "@fe-platform/ui/adapters/Card";
import { Empty } from "@fe-platform/ui/adapters/Empty";
import { Table, type TableColumn } from "@fe-platform/ui/adapters/Table";
import { LinkButton } from "./LinkButton";
import { coverText, knownForWholeWindow, outOfStockText } from "./domain/stock";

export interface StockItem extends ViewStockRow {
  title: string;
  variantName: string;
}

const outOfStock = (item: StockItem) => {
  const text = outOfStockText(item.outOfStockHours);
  return knownForWholeWindow(item.knownSince, Date.now())
    ? text
    : `${text} (từ ${formatNumericDate(item.knownSince)})`;
};

const outOfStockSince = (item: StockItem) => {
  if (!item.outOfStockSince) return "–";
  const time = formatDateTime(item.outOfStockSince);
  return item.outOfStockSince === item.knownSince ? `trước ${time}` : time;
};

const unitColumns: TableColumn<StockItem>[] = [
  { key: "title", title: "Sản phẩm", dataIndex: "title" },
  {
    key: "variant",
    title: "Phân loại",
    render: (i) => i.variantName || i.variantId || "–",
  },
  {
    key: "stock",
    title: "Tồn kho",
    align: "right",
    render: (i) => i.stock.toLocaleString("vi-VN"),
  },
];

const columns: TableColumn<StockItem>[] = [
  ...unitColumns,
  {
    key: "since",
    title: "Hết hàng từ",
    render: outOfStockSince,
  },
  { key: "time", title: "Hết hàng trong 30 ngày qua", render: outOfStock },
  {
    key: "sold",
    title: "Đã bán 30 ngày",
    align: "right",
    render: (i) => i.units30d.toLocaleString("vi-VN"),
  },
  {
    key: "cover",
    title: "Đủ bán trong",
    render: (i) => coverText(i.daysOfCover),
  },
  {
    key: "class",
    title: "Nhóm doanh thu",
    render: (i) => i.abcClass ?? "–",
  },
];

const UNSOLD_TITLE = "Không bán được trong 30 ngày";

export function StockCard({
  report,
  retryHref,
}: {
  report: {
    items: StockItem[];
    unitCount: number;
    outOfStockCount: number;
    unsoldCount: number;
    unsold: StockItem[] | null;
  } | null;
  retryHref: string;
}) {
  const retry = (
    <LinkButton href={retryHref} size="sm">
      Thử lại
    </LinkButton>
  );

  return (
    <Card data-testid="stock-card">
      <CardHeader>
        <CardTitle>Tồn kho</CardTitle>
      </CardHeader>
      <CardContent>
        {report === null ? (
          <Alert
            type="error"
            description="Không tải được dữ liệu tồn kho."
            action={retry}
          />
        ) : report.unitCount === 0 ? (
          <Empty description="Chưa có sản phẩm đang bán" />
        ) : (
          <div className="space-y-2">
            <p className="text-sm text-text-primary">
              {`${report.outOfStockCount} trên ${report.unitCount} mặt hàng đang hết hàng`}
            </p>
            <p className="text-sm text-text-primary">
              Đơn COD được tính khi hoàn tất.
            </p>
            <Table
              caption="Tồn kho"
              columns={columns}
              dataSource={report.items}
              rowKey={(i) => `${i.listingId}/${i.variantId}`}
              stack
            />
            <h4 className="pt-4 font-semibold text-sm text-text-primary">
              {UNSOLD_TITLE}
            </h4>
            {report.unsold === null ? (
              <Alert
                type="error"
                description="Không tải được danh sách hàng không bán được."
                action={retry}
              />
            ) : report.unsoldCount === 0 ? (
              <Empty description="Mọi sản phẩm còn hàng đều có người mua trong 30 ngày qua, hoặc mới đăng bán" />
            ) : (
              <Table
                caption={UNSOLD_TITLE}
                columns={unitColumns}
                dataSource={report.unsold}
                rowKey={(i) => `${i.listingId}/${i.variantId}`}
                stack
              />
            )}
          </div>
        )}
      </CardContent>
    </Card>
  );
}
