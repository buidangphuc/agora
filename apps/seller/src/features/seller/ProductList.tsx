import type { ListingPage } from "@/lib/gateway/listings";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import {
  Card,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@fe-platform/ui/adapters/Card";
import { Empty } from "@fe-platform/ui/adapters/Empty";
import { LinkButton } from "./LinkButton";
import { ProductTable } from "./ProductTable";
import { ProductTableEditor } from "./ProductTableEditor";
import { SellerFilterBar } from "./SellerFilterBar";
import { SellerPagination } from "./SellerPagination";
import { type ListParams, buildListHref } from "./domain/listParams";
import { LISTING_STATUS_OPTIONS } from "./domain/listingStatus";

/**
 * Product Table List of /seller: filter bar (URL), Table, Pagination.
 * `listings === null` = the read failed (Alert with retry above an empty table).
 */
export function ProductList({
  listings,
  params,
}: { listings: ListingPage | null; params: ListParams }) {
  const here = buildListHref("/seller", { q: params.q, status: params.status });
  const firstHref = buildListHref("/seller", {
    q: params.q,
    status: params.status,
  });
  const nextHref =
    listings && listings.nextCursor !== ""
      ? buildListHref("/seller", {
          ...params,
          cursor: listings.nextCursor,
          page: params.page + 1,
        })
      : null;
  const rows = listings ? listings.items : [];
  const filtering = params.q !== "" || params.status !== "all";

  let body: React.ReactNode;
  if (listings === null) {
    body = (
      <div className="p-4 sm:p-6">
        <Alert
          type="error"
          title="Không tải được danh sách sản phẩm"
          description="Có lỗi khi đọc dữ liệu từ máy chủ."
          action={
            <LinkButton href={here} size="sm">
              Thử lại
            </LinkButton>
          }
        />
      </div>
    );
  } else if (rows.length === 0) {
    body = (
      <div className="px-4 py-10 sm:px-6 sm:py-12">
        {filtering ? (
          <Empty
            description="Không có kết quả"
            action={
              <LinkButton href="/seller" size="sm">
                Xoá bộ lọc
              </LinkButton>
            }
          />
        ) : (
          <Empty
            description="Shop chưa có sản phẩm"
            action={
              <LinkButton href="/seller/new" size="sm">
                Thêm sản phẩm
              </LinkButton>
            }
          />
        )}
      </div>
    );
  } else {
    body = <ProductTable items={rows} />;
  }

  return (
    <Card>
      <CardHeader>
        <div className="min-w-0">
          <CardTitle>
            Sản phẩm{listings ? ` (${listings.total})` : ""}
          </CardTitle>
          <CardDescription>
            Quản lý giá bán, tồn kho và trạng thái hiển thị.
          </CardDescription>
        </div>
      </CardHeader>
      <ProductTableEditor
        key={`${params.status}:${params.q}:${params.cursor}`}
        items={rows}
        filter={
          <div className="border-b border-border-subtle p-4 sm:p-6">
            <SellerFilterBar
              basePath="/seller"
              q={params.q}
              status={params.status}
              statusOptions={LISTING_STATUS_OPTIONS}
              searchLabel="Tìm sản phẩm"
              placeholder="Tên sản phẩm hoặc mã"
            />
          </div>
        }
      >
        {body}
      </ProductTableEditor>
      {listings && (
        <div className="empty:hidden border-t border-border-subtle px-4 py-4 sm:px-6">
          <SellerPagination
            mode="cursor"
            current={params.page}
            firstHref={firstHref}
            nextHref={nextHref}
          />
        </div>
      )}
    </Card>
  );
}
