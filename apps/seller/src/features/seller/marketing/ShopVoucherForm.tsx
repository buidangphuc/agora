"use client";

import { parseVnDateTimeLocal } from "@/domain/dateTime";
import { FIELD_LIMITS } from "@fe-platform/contract/field-limits";
import { DiscountType } from "@fe-platform/contract/platform/promotion/v1/promotion_pb";
import { useAsyncAction } from "@fe-platform/ui";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Input } from "@fe-platform/ui/adapters/Input";
import { MoneyField } from "@fe-platform/ui/adapters/MoneyField";
import { Select } from "@fe-platform/ui/adapters/Select";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { useLeaveGuard } from "@fe-platform/ui/adapters/useLeaveGuard";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { createShopVoucherAction } from "../actions";
import { useFocusFirstError } from "../useFocusFirstError";

type Field = "code" | "value" | "quota" | "start" | "end";

const CODE = FIELD_LIMITS["promotion.voucher_code"];
const PERCENT = FIELD_LIMITS["promotion.voucher_percent"];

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
  const toast = useToast();
  const { formRef, focusError } = useFocusFirstError();
  useLeaveGuard(JSON.stringify(f) !== JSON.stringify(EMPTY));
  const set = (k: keyof typeof EMPTY) => (e: { target: { value: string } }) =>
    setF((p) => ({ ...p, [k]: e.target.value }));

  const start = parseVnDateTimeLocal(f.start);
  const end = parseVnDateTimeLocal(f.end);

  const percent = f.type === String(DiscountType.PERCENT);
  const amount = (k: keyof typeof EMPTY) => ({
    value: f[k] === "" ? null : Number(f[k]),
    onValueChange: (v: number | null) =>
      setF((p) => ({ ...p, [k]: v === null ? "" : String(v) })),
  });

  function validate() {
    const errs: Partial<Record<Field, string>> = {};
    const value = Number(f.value);
    const quota = Number(f.quota);
    const code = f.code.trim();
    if (!code) errs.code = "Vui lòng nhập mã voucher";
    else if (
      !/^[A-Za-z0-9]+$/.test(code) ||
      code.length < CODE.min ||
      code.length > CODE.max
    ) {
      errs.code = `Mã gồm ${CODE.min} đến ${CODE.max} chữ cái không dấu hoặc chữ số`;
    }
    if (!(value > 0)) errs.value = "Giá trị giảm phải lớn hơn 0";
    else if (percent && (!Number.isInteger(value) || value > PERCENT.max)) {
      errs.value = `Phần trăm phải là số nguyên từ ${PERCENT.min} đến ${PERCENT.max}`;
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
    if (Object.keys(errs).length > 0 || !start || !end) {
      focusError();
      return;
    }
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
      toast.success("Đã tạo voucher");
      router.refresh();
    } else {
      setServerError(res.error);
    }
  }

  return (
    <form ref={formRef} onSubmit={submit} noValidate className="space-y-4">
      <fieldset disabled={pending} className="m-0 space-y-4 border-0 p-0">
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <Input
            label="Mã voucher"
            required
            value={f.code}
            error={errors.code}
            helperText={`${f.code.length}/${CODE.max}`}
            onChange={set("code")}
          />
          <Select
            label="Loại giảm giá"
            value={f.type}
            onChange={(e) =>
              setF((p) => ({ ...p, type: e.target.value, value: "" }))
            }
            options={[
              { value: String(DiscountType.PERCENT), label: "Phần trăm (%)" },
              { value: String(DiscountType.FIXED), label: "Số tiền (đ)" },
            ]}
          />
          {percent ? (
            <Input
              label="Giá trị giảm"
              required
              type="number"
              min={0}
              value={f.value}
              error={errors.value}
              onChange={set("value")}
            />
          ) : (
            <MoneyField
              label="Giá trị giảm"
              required
              error={errors.value}
              {...amount("value")}
            />
          )}
          <Input
            label="Số lượt dùng"
            required
            type="number"
            min={1}
            value={f.quota}
            error={errors.quota}
            onChange={set("quota")}
          />
          <MoneyField label="Chi tiêu tối thiểu (đ)" {...amount("minSpend")} />
          <MoneyField label="Giảm tối đa (đ)" {...amount("maxDiscount")} />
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
