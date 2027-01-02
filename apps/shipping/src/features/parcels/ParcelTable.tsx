import { formatMoney } from "@fe-platform/ui";
import { Link } from "@fe-platform/ui/adapters/Link";
import { StatusTag } from "@fe-platform/ui/adapters/StatusTag";
import { Table, type TableColumn } from "@fe-platform/ui/adapters/Table";

import type { ParcelRow } from "./domain/rows";
import { directionText, stateMeaning, stateText } from "./domain/words";

export function parcelHref(code: string): string {
  return `/parcels/${encodeURIComponent(code)}`;
}

export function shopHref(shopId: string): string {
  return `/parcels?shop_id=${encodeURIComponent(shopId)}`;
}

export function ParcelTable({
  caption,
  rows,
  leading = [],
  trailing = [],
}: {
  caption: string;
  rows: ParcelRow[];
  leading?: TableColumn<ParcelRow>[];
  trailing?: TableColumn<ParcelRow>[];
}) {
  return (
    <Table<ParcelRow>
      caption={caption}
      stack
      rowKey="code"
      dataSource={rows}
      emptyText="Không có kiện nào"
      rowProps={(row) => ({ "data-testid": `parcel-${row.code}` })}
      columns={[
        ...leading,
        {
          key: "code",
          title: "Mã kiện",
          render: (row) => (
            <Link href={parcelHref(row.code)} variant="ghost" size="sm">
              {row.code}
            </Link>
          ),
        },
        {
          key: "shop",
          title: "Shop",
          render: (row) => (
            <Link href={shopHref(row.shopId)} variant="ghost" size="sm">
              {row.shopName}
            </Link>
          ),
        },
        {
          key: "direction",
          title: "Chiều",
          hideBelow: "md",
          render: (row) => directionText(row.direction),
        },
        {
          key: "state",
          title: "Trạng thái",
          render: (row) => (
            <StatusTag meaning={stateMeaning(row.state)}>
              {stateText(row.state)}
            </StatusTag>
          ),
        },
        {
          key: "toProvince",
          title: "Đến",
          dataIndex: "toProvince",
          hideBelow: "sm",
        },
        {
          key: "amount",
          title: "Thu hộ",
          align: "right",
          render: (row) => formatMoney(row.amountToCollect),
        },
        {
          key: "promisedAt",
          title: "Hẹn giao",
          dataIndex: "promisedAt",
          hideBelow: "md",
        },
        ...trailing,
      ]}
    />
  );
}
