"use client";

import { FIELD_LIMITS } from "@fe-platform/contract/field-limits";
import { useAsyncAction } from "@fe-platform/ui";
import { useState } from "react";

import type { ViewBundle } from "@/lib/gateway/listings";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from "@fe-platform/ui/adapters/Card";
import { FormItem } from "@fe-platform/ui/adapters/FormItem";
import { Input } from "@fe-platform/ui/adapters/Input";
import { MoneyField } from "@fe-platform/ui/adapters/MoneyField";
import { PriceTag } from "@fe-platform/ui/adapters/PriceTag";
import { Table, type TableColumn } from "@fe-platform/ui/adapters/Table";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { useLeaveGuard } from "@fe-platform/ui/adapters/useLeaveGuard";
import { ListingPicker } from "./ListingPicker";
import { createBundleAction } from "./actions";
import { useFocusFirstError } from "./useFocusFirstError";

type Field = "title" | "items" | "price";

const TITLE_MAX = FIELD_LIMITS["listing.bundle_title"].max;
const ITEMS = FIELD_LIMITS["listing.bundle_listings"];

/** Client-side rules, the same texts as createBundleAction. */
export function validateBundle(
  title: string,
  selected: number,
  price: number,
): Partial<Record<Field, string>> {
  const errors: Partial<Record<Field, string>> = {};
  if (!title.trim()) errors.title = "Nhập tên combo.";
  else if ([...title.trim()].length > TITLE_MAX) {
    errors.title = `Tên combo tối đa ${TITLE_MAX} ký tự.`;
  }
  if (selected < ITEMS.min) {
    errors.items = `Chọn ít nhất ${ITEMS.min} sản phẩm cho combo.`;
  } else if (selected > ITEMS.max) {
    errors.items = `Combo có tối đa ${ITEMS.max} sản phẩm.`;
  }
  if (!(price > 0)) errors.price = "Giá combo phải lớn hơn 0.";
  else if (!Number.isSafeInteger(price)) {
    errors.price = "Giá combo phải là số nguyên.";
  }
  return errors;
}

const bundleColumns: TableColumn<ViewBundle>[] = [
  { key: "title", title: "Combo", dataIndex: "title" },
  {
    key: "count",
    title: "Số sản phẩm",
    align: "right",
    render: (b) => b.listingIds.length,
  },
  {
    key: "price",
    title: "Giá combo",
    align: "right",
    render: (b) => <PriceTag price={b.bundlePrice} size="md" />,
  },
  { key: "createdAt", title: "Ngày tạo", dataIndex: "createdAt" },
];

/**
 * Bundle manager: pick >= 2 of the seller's listings, set a bundle price and
 * create a combo. The list comes from the server (`bundles`), so it refreshes
 * through revalidatePath after a successful create.
 */
export function BundleManager({ bundles }: { bundles: ViewBundle[] }) {
  const [title, setTitle] = useState("");
  const [price, setPrice] = useState("");
  const [selected, setSelected] = useState<string[]>([]);
  const [submitted, setSubmitted] = useState(false);
  const [error, setError] = useState("");
  const { isRunning: pending, run } = useAsyncAction();
  const toast = useToast();
  const { formRef, focusError } = useFocusFirstError();
  useLeaveGuard(title !== "" || price !== "" || selected.length > 0);

  const errors = validateBundle(title, selected.length, Number(price));
  const shown = (field: Field) => (submitted ? errors[field] : undefined);

  function toggle(id: string) {
    setSelected((prev) =>
      prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id],
    );
  }

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setSubmitted(true);
    setError("");
    if (Object.keys(errors).length > 0) {
      focusError();
      return;
    }
    const ran = await run(() =>
      createBundleAction(title, selected, Number(price)),
    );
    if (!ran.ok) return;
    const res = ran.value;
    if (res.ok) {
      setTitle("");
      setPrice("");
      setSelected([]);
      setSubmitted(false);
      toast.success("Đã tạo combo");
    } else {
      setError(res.error);
    }
  }

  return (
    <div className="space-y-6">
      <Card>
        <CardHeader>
          <CardTitle>Tạo combo mới</CardTitle>
        </CardHeader>
        <CardContent>
          <form
            ref={formRef}
            onSubmit={submit}
            noValidate
            className="space-y-4"
          >
            <fieldset disabled={pending} className="m-0 space-y-4 border-0 p-0">
              <Input
                required
                label="Tên combo"
                error={shown("title")}
                helperText={`${[...title].length}/${TITLE_MAX}`}
                value={title}
                onChange={(e) => setTitle(e.target.value)}
              />
              <MoneyField
                required
                label="Giá combo (đ)"
                error={shown("price")}
                value={price === "" ? null : Number(price)}
                onValueChange={(v) => setPrice(v === null ? "" : String(v))}
              />
              <FormItem
                group
                label={`Chọn sản phẩm (${selected.length} đã chọn)`}
                required
              >
                <ListingPicker
                  selectedIds={selected}
                  full={selected.length >= ITEMS.max}
                  error={shown("items")}
                  onToggle={(l) => toggle(l.id)}
                />
              </FormItem>
            </fieldset>
            {error && <Alert type="error" description={error} />}
            <Button type="submit" isLoading={pending}>
              Tạo combo
            </Button>
          </form>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle>Combo hiện có ({bundles.length})</CardTitle>
        </CardHeader>
        <CardContent>
          <Table
            caption="Combo hiện có"
            columns={bundleColumns}
            dataSource={bundles}
            rowKey="id"
            emptyText="Chưa có combo nào"
            stack
          />
        </CardContent>
      </Card>
    </div>
  );
}
