import type { ViewMyShareLink } from "@/lib/gateway/sharing";
import { ShareTargetType } from "@fe-platform/contract/platform/sharing/v1/sharing_pb";
import { Link } from "@fe-platform/ui/adapters/Link";
import { Table, type TableColumn } from "@fe-platform/ui/adapters/Table";

import { DeleteShareLinkButton } from "./DeleteShareLinkButton";

const TARGETS: Record<ShareTargetType, { label: string; path?: string }> = {
  [ShareTargetType.UNSPECIFIED]: { label: "Không xác định" },
  [ShareTargetType.LISTING]: { label: "Sản phẩm", path: "/listing/" },
  [ShareTargetType.SHOP]: { label: "Gian hàng", path: "/shop/" },
  [ShareTargetType.SELLER]: { label: "Người bán", path: "/shop/" },
  [ShareTargetType.REFERRAL]: { label: "Lời mời" },
};

function Target({ link }: { link: ViewMyShareLink }) {
  const { label, path } =
    TARGETS[link.target] ?? TARGETS[ShareTargetType.UNSPECIFIED];
  if (!path) return <span>{label}</span>;
  return (
    <Link href={`${path}${encodeURIComponent(link.targetId)}`}>{label}</Link>
  );
}

const COLUMNS: TableColumn<ViewMyShareLink>[] = [
  { key: "target", title: "Đã chia sẻ", render: (l) => <Target link={l} /> },
  {
    key: "code",
    title: "Link",
    render: (l) => (
      <span className="font-mono text-sm">{`/s/${l.shortCode}`}</span>
    ),
  },
  {
    key: "clicks",
    title: "Lượt mở",
    align: "right",
    render: (l) => <span className="tabular-nums">{l.clickCount}</span>,
  },
  {
    key: "created",
    title: "Ngày tạo",
    dataIndex: "createdAt",
    hideBelow: "sm",
  },
  {
    key: "actions",
    title: "Thao tác",
    render: (l) =>
      l.target === ShareTargetType.REFERRAL ? null : (
        <DeleteShareLinkButton shortCode={l.shortCode} />
      ),
  },
];

export function SharedLinks({
  page,
}: {
  page: { links: ViewMyShareLink[]; nextCursor: string } | null;
}) {
  if (!page) {
    return (
      <p role="alert" className="text-sm text-text-secondary">
        Không tải được link đã chia sẻ. Vui lòng thử lại sau.
      </p>
    );
  }
  return (
    <div className="space-y-4">
      <Table<ViewMyShareLink>
        caption="Link đã chia sẻ"
        columns={COLUMNS}
        dataSource={page.links}
        rowKey="shortCode"
        emptyText="Bạn chưa chia sẻ link nào."
      />
      {page.nextCursor ? (
        <div className="flex justify-end">
          <Link
            href={`/account/referral?links=${encodeURIComponent(page.nextCursor)}`}
            variant="secondary"
            size="sm"
          >
            Trang sau
          </Link>
        </div>
      ) : null}
    </div>
  );
}
