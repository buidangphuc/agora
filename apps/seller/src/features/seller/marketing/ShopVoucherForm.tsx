"use client";

import { parseVnDateTimeLocal } from "@/domain/dateTime";
import { DiscountType } from "@fe-platform/contract/platform/promotion/v1/promotion_pb";
import { useAsyncAction } from "@fe-platform/ui";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Input } from "@fe-platform/ui/adapters/Input";
import { Select } from "@fe-platform/ui/adapters/Select";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { createShopVoucherAction } from "../actions";

type Field = "code" | "value" | "quota" | "start" | "end";

const EMPTY = {
  code: "",
  type: String(DiscountType.PERCENT),
  value: "",
  minSpend: "",
  maxDiscount: "",
  quota: "",
  start: "",
  end: "",
};

export function ShopVoucherForm() {
  const router = useRouter();
  const [f, setF] = useState(EMPTY);
  const [errors, setErrors] = useState<Partial<Record<Field, string>>>({});
  const [serverError, setServerError] = useState("");
  const { isRunning: pending, run } = useAsyncAction();
  const set = (k: keyof typeof EMPTY) => (e: { target: { value: string } }) =>
    setF((p) => ({ ...p, [k]: e.target.value }));

  const start = parseVnDateTimeLocal(f.start);
  const end = parseVnDateTimeLocal(f.end);

  function validate() {
    const errs: Partial<Record<Field, string>> = {};
    const value = Number(f.value);
    const quota = Number(f.quota);
    if (!f.code.trim()) errs.code = "Vui lòng nhập mã voucher";
    if (!(value > 0)) errs.value = "Giá trị giảm phải lớn hơn 0";
    else if (f.type === String(DiscountType.PERCENT) && value > 100) {
      errs.value = "Giảm theo phần trăm tối đa 100";
    }
    if (!Number.isInteger(quota) || quota < 1) {
      errs.quota = "Số lượt dùng phải từ 1 trở lên";
    }
    if (!start) errs.start = "Chọn thời gian bắt đầu";
    if (!end) errs.end = "Chọn thời gian kết thúc";
    else if (start && end <= start) {
      errs.end = "Thời gian kết thúc phải sau thời gian bắt đầu";
    }
    return errs;
  }

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    if (pending) return;
    const errs = validate();
    setErrors(errs);
    setServerError("");
    if (Object.keys(errs).length > 0 || !start || !end) return;
    const ran = await run(() =>
      createShopVoucherAction({
        code: f.code.trim(),
        discountType: Number(f.type) as DiscountType,
        discountValue: Number(f.value),
        minSpend: Number(f.minSpend) || 0,
        maxDiscount: Number(f.maxDiscount) || 0,
        quota: Number(f.quota),
        startsAt: start,
        endsAt: end,
      }),
    );
    if (!ran.ok) return;
    const res = ran.value;
    if (res.ok) {
      setF(EMPTY);
      router.refresh();
    } else {
      setServerError(res.error);
    }
  }

  return (
    <form onSubmit={submit} noValidate className="space-y-4">
      <fieldset disabled={pending} className="m-0 space-y-4 border-0 p-0">
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <Input
            label="Mã voucher"
            required
            value={f.code}
            error={errors.code}
            onChange={set("code")}
          />
          <Select
            label="Loại giảm giá"
            value={f.type}
            onChange={set("type")}
            options={[
              { value: String(DiscountType.PERCENT), label: "Phần trăm (%)" },
              { value: String(DiscountType.FIXED), label: "Số tiền (₫)" },
            ]}
          />
          <Input
            label="Giá trị giảm"
            required
            type="number"
            min={0}
            value={f.value}
            error={errors.value}
            onChange={set("value")}
          />
          <Input
            label="Số lượt dùng"
            required
            type="number"
            min={1}
            value={f.quota}
            error={errors.quota}
            onChange={set("quota")}
          />
          <Input
            label="Chi tiêu tối thiểu (₫)"
            type="number"
            min={0}
            value={f.minSpend}
            onChange={set("minSpend")}
          />
          <Input
            label="Giảm tối đa (₫)"
            type="number"
            min={0}
            value={f.maxDiscount}
            onChange={set("maxDiscount")}
          />
          <Input
            label="Bắt đầu (giờ Việt Nam)"
            required
            type="datetime-local"
            value={f.start}
            error={errors.start}
            onChange={set("start")}
          />
          <Input
            label="Kết thúc (giờ Việt Nam)"
            required
            type="datetime-local"
            value={f.end}
            error={errors.end}
            onChange={set("end")}
          />
        </div>
      </fieldset>
      {Object.keys(errors).length > 0 && (
        <p role="alert" className="text-sm text-danger">
          Vui lòng kiểm tra lại các trường được đánh dấu.
        </p>
      )}
      {serverError && <Alert type="error" description={serverError} />}
      <Button type="submit" isLoading={pending}>
        Tạo voucher
      </Button>
    </form>
  );
}
