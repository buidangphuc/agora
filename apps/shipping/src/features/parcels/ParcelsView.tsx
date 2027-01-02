import { Button } from "@fe-platform/ui/adapters/Button";
import { Checkbox } from "@fe-platform/ui/adapters/Checkbox";
import { FilterBar } from "@fe-platform/ui/adapters/FilterBar";
import { Input } from "@fe-platform/ui/adapters/Input";
import { Link } from "@fe-platform/ui/adapters/Link";
import { PageHeader } from "@fe-platform/ui/adapters/PageHeader";
import { Pagination } from "@fe-platform/ui/adapters/Pagination";
import { Select } from "@fe-platform/ui/adapters/Select";

import { ParcelBoard } from "./ParcelBoard";
import {
  type ParcelFilters,
  type SearchParams,
  listAddress,
  listHref,
  pageParams,
} from "./domain/filters";
import { STATES } from "./domain/moves";
import type { ParcelRow, ProvinceOption } from "./domain/rows";
import { stateText } from "./domain/words";

function FilterForm({
  filters,
  provinces,
}: {
  filters: ParcelFilters;
  provinces: ProvinceOption[];
}) {
  return (
    <form
      key={listHref(filters, { pageToken: "" })}
      action="/parcels"
      className="grid gap-3 md:grid-cols-4"
    >
      {filters.state ? (
        <input type="hidden" name="state" value={filters.state} />
      ) : null}
      <Input
        label="Mã kiện hoặc mã đơn"
        name="search"
        defaultValue={filters.search}
      />
      <Select
        label="Tỉnh đến"
        name="to_province"
        defaultValue={filters.province ? String(filters.province) : ""}
        options={[
          { value: "", label: "Tất cả" },
          ...provinces.map((province) => ({
            value: String(province.code),
            label: province.name,
          })),
        ]}
      />
      {filters.shopId ? (
        <input type="hidden" name="shop_id" value={filters.shopId} />
      ) : null}
      <Input
        label="Tạo từ ngày"
        type="date"
        name="created_from"
        defaultValue={filters.from}
      />
      <Input
        label="Đến ngày"
        type="date"
        name="created_to"
        defaultValue={filters.to}
      />
      <Checkbox label="Trễ hẹn" name="late" defaultChecked={filters.late} />
      <Checkbox label="Đứng yên" name="stuck" defaultChecked={filters.stuck} />
      <Button type="submit">Lọc</Button>
    </form>
  );
}

function filtered(filters: ParcelFilters): boolean {
  return listHref(filters, { pageToken: "" }) !== "/parcels";
}

export function ParcelsView({
  rows,
  filters,
  params,
  shopName,
  nextPageToken,
  canEdit,
  provinces,
  problem,
}: {
  rows: ParcelRow[];
  filters: ParcelFilters;
  params: SearchParams;
  shopName?: string;
  nextPageToken: string;
  canEdit: boolean;
  provinces: ProvinceOption[];
  problem?: string;
}) {
  return (
    <div className="space-y-4">
      <PageHeader app="work" title="Kiện hàng" />
      <div className="max-md:[&>nav>*]:shrink-0 max-md:[&>nav>*]:whitespace-nowrap max-md:[&>nav]:flex-nowrap max-md:[&>nav]:overflow-x-auto max-md:[&_[aria-current]]:sticky max-md:[&_[aria-current]]:left-0 max-md:[&_[aria-current]]:right-0">
        <FilterBar
          label="Trạng thái kiện"
          filters={[0, ...STATES].map((state) => ({
            id: String(state),
            label: state ? stateText(state) : "Tất cả",
          }))}
          current={String(filters.state)}
          hrefFor={(id) =>
            listHref(filters, { state: Number(id), pageToken: "" })
          }
        />
      </div>
      {filtered(filters) ? (
        <Link href="/parcels" variant="ghost" size="sm">
          Xóa lọc
        </Link>
      ) : null}
      {filters.shopId ? (
        <p className="flex flex-wrap items-center gap-3 text-sm text-text-primary">
          <span>Shop: {shopName ?? filters.shopId}</span>
          <Link
            href={listHref(filters, { shopId: "", pageToken: "" })}
            variant="ghost"
            size="sm"
          >
            Bỏ lọc shop
          </Link>
        </p>
      ) : null}
      <FilterForm filters={filters} provinces={provinces} />
      <ParcelBoard
        rows={rows}
        canEdit={canEdit}
        problem={problem}
        filters={filters}
        listPath={listAddress(filters, params)}
      />
      {problem ? null : (
        <Pagination
          pathname="/parcels"
          params={pageParams(filters, params)}
          nextCursor={nextPageToken}
        />
      )}
    </div>
  );
}
