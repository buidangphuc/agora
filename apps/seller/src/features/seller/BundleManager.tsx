"use client";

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
import { PriceTag } from "@fe-platform/ui/adapters/PriceTag";
import { Table, type TableColumn } from "@fe-platform/ui/adapters/Table";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { ListingPicker } from "./ListingPicker";
import { createBundleAction } from "./actions";

type Field = "title" | "items" | "price";

/** Client-side rules, the same texts as createBundleAction. */
export function validateBundle(
  title: string,
  selected: number,
  price: number,
): Partial<Record<Field, string>> {
  const errors: Partial<Record<Field, string>> = {};
  if (!title.trim()) errors.title = "Nhập tên combo.";
  if (selected < 2) errors.items = "Chọn ít nhất 2 sản phẩm cho combo.";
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
      if (errors.items) toast.error(errors.items);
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
      toast.error(res.error);
    }
  }

  return (
    <div className="space-y-6">
      <Card>
        <CardHeader>
          <CardTitle>Tạo combo mới</CardTitle>
        </CardHeader>
        <CardContent>
          <form onSubmit={submit} noValidate className="space-y-4">
            <fieldset disabled={pending} className="m-0 space-y-4 border-0 p-0">
              <Input
                required
                label="Tên combo"
                error={shown("title")}
                value={title}
                onChange={(e) => setTitle(e.target.value)}
              />
              <Input
                required
                label="Giá combo (đ)"
                error={shown("price")}
                type="number"
                min={0}
                value={price}
                onChange={(e) => setPrice(e.target.value)}
              />
              <FormItem
                group
                label={`Chọn sản phẩm (${selected.length} đã chọn)`}
                required
                status={shown("items") ? "error" : undefined}
                help={shown("items")}
              >
                <ListingPicker
                  selectedIds={selected}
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
