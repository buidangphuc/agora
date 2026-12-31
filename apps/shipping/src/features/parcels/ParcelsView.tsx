import { Button } from "@fe-platform/ui/adapters/Button";
import { Checkbox } from "@fe-platform/ui/adapters/Checkbox";
import { Input } from "@fe-platform/ui/adapters/Input";
import { Link } from "@fe-platform/ui/adapters/Link";
import { Select } from "@fe-platform/ui/adapters/Select";
import { Tabs } from "@fe-platform/ui/adapters/Tabs";

import { ParcelBoard } from "./ParcelBoard";
import { Problem } from "./Problem";
import { type ParcelFilters, listHref } from "./domain/filters";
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
    <form action="/parcels" className="grid gap-3 md:grid-cols-4">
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
      <Input label="Mã shop" name="shop_id" defaultValue={filters.shopId} />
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

export function ParcelsView({
  rows,
  filters,
  nextPageToken,
  canEdit,
  provinces,
  problem,
}: {
  rows: ParcelRow[];
  filters: ParcelFilters;
  nextPageToken: string;
  canEdit: boolean;
  provinces: ProvinceOption[];
  problem?: string;
}) {
  return (
    <div className="space-y-4">
      <h1 className="text-2xl font-bold text-text-primary">Kiện hàng</h1>
      <Tabs
        items={[0, ...STATES].map((state) => ({
          id: String(state),
          label: state ? stateText(state) : "Tất cả",
        }))}
        activeId={String(filters.state)}
        hrefFor={(id) =>
          listHref(filters, { state: Number(id), pageToken: "" })
        }
      />
      <FilterForm filters={filters} provinces={provinces} />
      {problem ? (
        <Problem kind={problem} />
      ) : (
        <ParcelBoard rows={rows} canEdit={canEdit} />
      )}
      {nextPageToken ? (
        <Link href={listHref(filters, { pageToken: nextPageToken })}>
          Trang sau
        </Link>
      ) : null}
    </div>
  );
}
