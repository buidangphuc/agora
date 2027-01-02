import { formatMoney } from "@fe-platform/ui";
import { Link } from "@fe-platform/ui/adapters/Link";
import { Table, type TableColumn } from "@fe-platform/ui/adapters/Table";
import { Tag } from "@fe-platform/ui/adapters/Tag";

import type { ParcelRow } from "./domain/rows";
import { directionText, stateText } from "./domain/words";

export function parcelHref(code: string): string {
  return `/parcels/${encodeURIComponent(code)}`;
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
      rowKey="code"
      dataSource={rows}
      emptyText="Không có kiện nào"
      rowProps={(row) => ({ "data-testid": `parcel-${row.code}` })}
      columns={[
        ...leading,
        {
          key: "code",
          title: "Mã kiện",
          render: (row) => <Link href={parcelHref(row.code)}>{row.code}</Link>,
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
          render: (row) => <Tag>{stateText(row.state)}</Tag>,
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
