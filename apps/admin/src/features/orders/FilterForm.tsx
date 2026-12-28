import { Button } from "@fe-platform/ui/adapters/Button";
import { Input } from "@fe-platform/ui/adapters/Input";
import { Link } from "@fe-platform/ui/adapters/Link";
import { Select } from "@fe-platform/ui/adapters/Select";

import { type FilterParams, ORDER_STATUS_OPTIONS } from "./domain/orderFilters";

export function FilterForm({
  action,
  params,
  full = false,
}: {
  action: string;
  params: FilterParams;
  full?: boolean;
}) {
  return (
    <form
      method="get"
      action={action}
      className="grid grid-cols-1 gap-3 md:grid-cols-3"
    >
      <Input
        label="Mã đơn"
        name="order_id"
        defaultValue={params.order_id ?? ""}
      />
      <Input
        label="Mã người mua"
        name="buyer_id"
        defaultValue={params.buyer_id ?? ""}
      />
      <Input
        label="Mã người bán"
        name="seller_id"
        defaultValue={params.seller_id ?? ""}
      />
      {full ? (
        <>
          <Select
            label="Trạng thái"
            name="status"
            defaultValue={params.status ?? ""}
            options={[
              { value: "", label: "Tất cả" },
              ...ORDER_STATUS_OPTIONS.map(({ value, label }) => ({
                value,
                label,
              })),
            ]}
          />
          <Input
            label="Từ ngày"
            name="from"
            type="date"
            defaultValue={params.from ?? ""}
          />
          <Input
            label="Đến ngày"
            name="to"
            type="date"
            defaultValue={params.to ?? ""}
          />
        </>
      ) : (
        <input type="hidden" name="status" value={params.status ?? ""} />
      )}
      <div className="flex items-end gap-3">
        <Button type="submit">Lọc</Button>
        <Link href={action} variant="subtle">
          Xóa bộ lọc
        </Link>
      </div>
    </form>
  );
}
