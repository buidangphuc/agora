import { formatVnMinutes } from "@/domain/dateTime";
import { ReadFailure } from "@/features/undos/ReadFailure";
import type { ReviewRow } from "@/lib/gateway/reviews";
import { Card } from "@fe-platform/ui/adapters/Card";
import { ExpiringLink } from "@fe-platform/ui/adapters/ExpiringLink";
import { FilterBar } from "@fe-platform/ui/adapters/FilterBar";
import { PageHeader } from "@fe-platform/ui/adapters/PageHeader";
import { Pagination } from "@fe-platform/ui/adapters/Pagination";
import { Table, type TableColumn } from "@fe-platform/ui/adapters/Table";

import { ReviewVisibilityControl } from "./ReviewVisibilityControl";
import { REVIEWS_PAGE_SIZE, STARS, reviewsHref } from "./domain/reviewParams";

const inputClass =
  "w-full rounded-md border border-border-strong bg-surface-card px-3 py-1.5 text-sm text-text-primary";

const REVIEW_COLUMNS: TableColumn<ReviewRow>[] = [
  { key: "author", title: "Người mua", dataIndex: "author" },
  {
    key: "rating",
    title: "Số sao",
    render: (r) => (
      <span className="whitespace-nowrap">{`${r.rating} sao`}</span>
    ),
  },
  {
    key: "comment",
    title: "Nội dung",
    render: (r) => (
      <p className="max-w-md whitespace-pre-wrap break-words">{r.comment}</p>
    ),
  },
  {
    key: "photos",
    title: "Ảnh",
    render: (r) => (
      <div className="flex flex-col gap-1">
        {r.photos.map((url, i) => (
          <ExpiringLink
            key={url}
            href={url}
            className="whitespace-nowrap underline"
          >
            {`Ảnh ${i + 1}`}
          </ExpiringLink>
        ))}
      </div>
    ),
  },
  {
    key: "verified",
    title: "Mua hàng",
    render: (r) => (r.verified ? "Đã mua hàng" : "Chưa xác minh"),
  },
  {
    key: "created",
    title: "Ngày viết",
    render: (r) => (
      <span className="whitespace-nowrap text-sm text-text-secondary">
        {formatVnMinutes(r.createdAt)}
      </span>
    ),
  },
];

const COLUMNS: TableColumn<ReviewRow>[] = [
  ...REVIEW_COLUMNS,
  {
    key: "actions",
    title: "Thao tác",
    render: (r) => <ReviewVisibilityControl reviewId={r.id} hidden={false} />,
  },
];

const HIDDEN_COLUMNS: TableColumn<ReviewRow>[] = [
  ...REVIEW_COLUMNS,
  {
    key: "hiddenAt",
    title: "Ngày ẩn",
    render: (r) => (
      <span className="whitespace-nowrap text-sm text-text-secondary">
        {formatVnMinutes(r.hiddenAt ?? "")}
      </span>
    ),
  },
  {
    key: "hideReason",
    title: "Lý do ẩn",
    render: (r) => (
      <p className="max-w-xs whitespace-pre-wrap break-words">{r.hideReason}</p>
    ),
  },
  {
    key: "actions",
    title: "Thao tác",
    render: (r) => <ReviewVisibilityControl reviewId={r.id} hidden />,
  },
];

function ReviewViews({
  listing,
  hidden,
}: { listing: string; hidden: boolean }) {
  return (
    <FilterBar
      label="Trạng thái đánh giá"
      filters={[
        { id: "visible", label: "Đang hiện" },
        { id: "hidden", label: "Đã ẩn" },
      ]}
      current={hidden ? "hidden" : "visible"}
      hrefFor={(id) => reviewsHref(listing, 0, 1, id === "hidden")}
    />
  );
}

export function ReviewsView({
  listing,
  rating,
  page,
  hidden = false,
  canHide,
  total,
  rows,
  error,
}: {
  listing: string;
  rating: number;
  page: number;
  hidden?: boolean;
  canHide: boolean;
  total: number;
  rows: ReviewRow[];
  error?: string;
}) {
  const all = hidden ? HIDDEN_COLUMNS : COLUMNS;
  const columns = canHide ? all : all.filter((c) => c.key !== "actions");
  return (
    <div className="mx-auto max-w-6xl space-y-4 p-6">
      <PageHeader app="work" title="Đánh giá sản phẩm" />
      <form
        method="get"
        action="/admin/reviews"
        className="grid grid-cols-1 items-end gap-3 md:grid-cols-3"
      >
        <div className="flex flex-col gap-1">
          <label
            htmlFor="reviews-listing"
            className="text-xs text-text-secondary"
          >
            Mã tin đăng
          </label>
          <input
            id="reviews-listing"
            name="listing"
            type="text"
            required
            defaultValue={listing}
            className={inputClass}
          />
        </div>
        {hidden ? (
          <input type="hidden" name="view" value="hidden" />
        ) : (
          <div className="flex flex-col gap-1">
            <label
              htmlFor="reviews-rating"
              className="text-xs text-text-secondary"
            >
              Số sao
            </label>
            <select
              id="reviews-rating"
              name="rating"
              defaultValue={rating ? String(rating) : ""}
              className={inputClass}
            >
              <option value="">Tất cả</option>
              {STARS.map((n) => (
                <option key={n} value={n}>
                  {`${n} sao`}
                </option>
              ))}
            </select>
          </div>
        )}
        <div>
          <button
            type="submit"
            className="rounded-md bg-action-primary px-4 py-2 text-sm text-text-inverse hover:bg-action-primary-hover"
          >
            Xem
          </button>
        </div>
      </form>
      {listing ? <ReviewViews listing={listing} hidden={hidden} /> : null}
      {error ? (
        <ReadFailure text={error} />
      ) : listing ? (
        <>
          <Card>
            <Table<ReviewRow>
              caption="Đánh giá sản phẩm"
              columns={columns}
              dataSource={rows}
              rowKey="id"
              emptyText="Không có đánh giá nào."
            />
          </Card>
          <Pagination
            current={page}
            total={total}
            pageSize={REVIEWS_PAGE_SIZE}
            hrefFor={(p) => reviewsHref(listing, rating, p, hidden)}
          />
        </>
      ) : (
        <p className="text-sm text-text-secondary">
          Nhập mã tin đăng để xem đánh giá.
        </p>
      )}
    </div>
  );
}
