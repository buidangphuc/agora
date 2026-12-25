"use client";

import { parseVnDateTimeLocal } from "@/domain/dateTime";
import { useAsyncAction } from "@fe-platform/ui";
import { useRouter } from "next/navigation";
import { useRef, useState } from "react";

import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Input } from "@fe-platform/ui/adapters/Input";
import { createCampaignAction } from "../actions";
import { ListingPicker, type PickedListing } from "./ListingPicker";

type Field = "listing" | "price" | "cap" | "limit" | "start" | "end";

const EMPTY = { price: "", cap: "", limit: "", start: "", end: "" };

export function FlashSaleForm() {
  const router = useRouter();
  const [listing, setListing] = useState<PickedListing | null>(null);
  const [f, setF] = useState(EMPTY);
  const [errors, setErrors] = useState<Partial<Record<Field, string>>>({});
  const [serverError, setServerError] = useState("");
  const { isRunning: pending, run } = useAsyncAction();
  const inFlight = useRef(false);
  const key = useRef("");
  const set = (k: keyof typeof EMPTY) => (e: { target: { value: string } }) =>
    setF((p) => ({ ...p, [k]: e.target.value }));

  const start = parseVnDateTimeLocal(f.start);
  const end = parseVnDateTimeLocal(f.end);

  function validate() {
    const errs: Partial<Record<Field, string>> = {};
    const price = Number(f.price);
    const cap = Number(f.cap);
    if (!listing) errs.listing = "Chọn sản phẩm cho flash sale";
    if (!(price > 0)) errs.price = "Giá flash sale phải lớn hơn 0";
    if (!Number.isInteger(cap) || cap < 1) {
      errs.cap = "Số lượng tối đa phải từ 1 trở lên";
    }
    const limit = Number(f.limit);
    if (f.limit !== "" && (!Number.isInteger(limit) || limit < 1)) {
      errs.limit = "Giới hạn phải từ 1 trở lên, hoặc để trống";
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
    if (inFlight.current) return;
    const errs = validate();
    setErrors(errs);
    setServerError("");
    if (Object.keys(errs).length > 0 || !listing || !start || !end) return;
    if (!key.current) key.current = crypto.randomUUID();
    inFlight.current = true;
    try {
      const ran = await run(() =>
        createCampaignAction({
          listingId: listing.id,
          salePrice: Number(f.price),
          stockCap: Number(f.cap),
          perBuyerLimit: Number(f.limit),
          startsAt: start,
          endsAt: end,
          idempotencyKey: key.current,
        }),
      );
      if (!ran.ok) return;
      const res = ran.value;
      if (res.ok) {
        key.current = "";
        setF(EMPTY);
        setListing(null);
        router.refresh();
      } else {
        setServerError(res.error);
      }
    } finally {
      inFlight.current = false;
    }
  }

  return (
    <form onSubmit={submit} noValidate className="space-y-4">
      <fieldset disabled={pending} className="m-0 space-y-4 border-0 p-0">
        <ListingPicker onSelect={setListing} />
        {listing && <p className="text-sm">Đã chọn: {listing.title}</p>}
        {errors.listing && (
          <p role="alert" className="text-sm text-danger">
            {errors.listing}
          </p>
        )}
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <Input
            label="Giá flash sale (₫)"
            required
            type="number"
            min={0}
            value={f.price}
            error={errors.price}
            onChange={set("price")}
          />
          <Input
            label="Số lượng tối đa"
            required
            type="number"
            min={1}
            value={f.cap}
            error={errors.cap}
            onChange={set("cap")}
          />
          <Input
            label="Giới hạn mỗi người mua"
            helperText="Để trống nếu không giới hạn"
            type="number"
            min={1}
            value={f.limit}
            error={errors.limit}
            onChange={set("limit")}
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
        Tạo flash sale
      </Button>
    </form>
  );
}
