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
import { knownForWholeWindow, outOfStockText } from "./domain/stock";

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

const columns: TableColumn<StockItem>[] = [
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
  {
    key: "since",
    title: "Hết hàng từ",
    render: (i) =>
      i.outOfStockSince ? formatDateTime(i.outOfStockSince) : "–",
  },
  { key: "time", title: "Hết hàng trong 30 ngày qua", render: outOfStock },
];

export function StockCard({
  report,
  retryHref,
}: {
  report: {
    items: StockItem[];
    unitCount: number;
    outOfStockCount: number;
  } | null;
  retryHref: string;
}) {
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
            action={
              <LinkButton href={retryHref} size="sm">
                Thử lại
              </LinkButton>
            }
          />
        ) : report.unitCount === 0 ? (
          <Empty description="Chưa có sản phẩm đang bán" />
        ) : (
          <div className="space-y-2">
            <p className="text-sm text-text-primary">
              {`${report.outOfStockCount} trên ${report.unitCount} mặt hàng đang hết hàng`}
            </p>
            <Table
              caption="Tồn kho"
              columns={columns}
              dataSource={report.items}
              rowKey={(i) => `${i.listingId}/${i.variantId}`}
            />
          </div>
        )}
      </CardContent>
    </Card>
  );
}
