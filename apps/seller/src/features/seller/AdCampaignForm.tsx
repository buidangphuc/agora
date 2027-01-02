"use client";

import type { ViewAdLimits } from "@/lib/gateway/promotion-ads";

import { formatMoney, useAsyncAction } from "@fe-platform/ui";
import { useState } from "react";

import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from "@fe-platform/ui/adapters/Card";
import { FormItem } from "@fe-platform/ui/adapters/FormItem";
import { MoneyField } from "@fe-platform/ui/adapters/MoneyField";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { useLeaveGuard } from "@fe-platform/ui/adapters/useLeaveGuard";
import { ListingPicker } from "./ListingPicker";
import { createAdCampaignAction } from "./actions";
import { useFocusFirstError } from "./useFocusFirstError";

type Field = "listing" | "budget" | "bid";

/** Client-side rules, the same texts as createAdCampaignAction. */
export function validateAdCampaign(
  listingId: string,
  budget: number,
  bid: number,
  limits?: ViewAdLimits,
): Partial<Record<Field, string>> {
  const errors: Partial<Record<Field, string>> = {};
  if (!listingId) errors.listing = "Chọn sản phẩm cần quảng cáo.";
  if (!(budget > 0)) errors.budget = "Ngân sách phải lớn hơn 0.";
  else if (!Number.isSafeInteger(budget)) {
    errors.budget = "Ngân sách phải là số nguyên.";
  }
  const { minBid = 0, maxBid = 0, maxBudget = 0 } = limits ?? {};
  if (maxBudget > 0 && budget > maxBudget) {
    errors.budget = `Ngân sách tối đa là ${formatMoney(maxBudget)}.`;
  }
  if (!(bid > 0)) errors.bid = "Giá thầu phải lớn hơn 0.";
  else if (bid < minBid) {
    errors.bid = `Giá thầu tối thiểu là ${formatMoney(minBid)}.`;
  } else if (maxBid > 0 && bid > maxBid) {
    errors.bid = `Giá thầu tối đa là ${formatMoney(maxBid)}.`;
  } else if (!Number.isSafeInteger(bid)) {
    errors.bid = "Giá thầu phải là số nguyên.";
  } else if (budget > 0 && budget < bid) {
    errors.budget = "Ngân sách phải lớn hơn hoặc bằng giá thầu.";
  }
  return errors;
}

/**
 * Sponsored-ad campaign form (Ant Basic Form): pick a listing, set budget and
 * bid, launch. Wired to promotion through createAdCampaignAction.
 */
export function AdCampaignForm({ limits }: { limits?: ViewAdLimits }) {
  const [listingId, setListingId] = useState("");
  const [budget, setBudget] = useState("");
  const [bid, setBid] = useState("");
  const [submitted, setSubmitted] = useState(false);
  const [error, setError] = useState("");
  const { isRunning: pending, run } = useAsyncAction();
  const toast = useToast();
  const { formRef, focusError } = useFocusFirstError();
  useLeaveGuard(listingId !== "" || budget !== "" || bid !== "");

  const errors = validateAdCampaign(
    listingId,
    Number(budget),
    Number(bid),
    limits,
  );

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setSubmitted(true);
    setError("");
    if (Object.keys(errors).length > 0) {
      focusError();
      return;
    }
    const ran = await run(() =>
      createAdCampaignAction(listingId, Number(budget), Number(bid)),
    );
    if (!ran.ok) return;
    const res = ran.value;
    if (res.ok) {
      setListingId("");
      setBudget("");
      setBid("");
      setSubmitted(false);
      toast.success("Đã tạo chiến dịch quảng cáo");
    } else if (!res.ok) {
      setError(res.error);
    }
  }

  const shown = (field: Field) => (submitted ? errors[field] : undefined);

  return (
    <div className="space-y-6">
      <Card>
        <CardHeader>
          <CardTitle>Tạo chiến dịch mới</CardTitle>
        </CardHeader>
        <CardContent>
          <form
            ref={formRef}
            onSubmit={submit}
            noValidate
            className="space-y-4"
          >
            <fieldset disabled={pending} className="m-0 space-y-4 border-0 p-0">
              <FormItem group label="Sản phẩm" required>
                <ListingPicker
                  selectedIds={listingId ? [listingId] : []}
                  error={shown("listing")}
                  onToggle={(l) =>
                    setListingId((id) => (id === l.id ? "" : l.id))
                  }
                />
              </FormItem>
              <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
                <MoneyField
                  required
                  label="Ngân sách (đ)"
                  error={shown("budget")}
                  value={budget === "" ? null : Number(budget)}
                  onValueChange={(v) => setBudget(v === null ? "" : String(v))}
                />
                <MoneyField
                  required
                  label="Giá thầu mỗi lượt (đ)"
                  error={shown("bid")}
                  value={bid === "" ? null : Number(bid)}
                  onValueChange={(v) => setBid(v === null ? "" : String(v))}
                />
              </div>
            </fieldset>
            {error && <Alert type="error" description={error} />}
            <Button type="submit" isLoading={pending}>
              Chạy quảng cáo
            </Button>
          </form>
        </CardContent>
      </Card>
    </div>
  );
}
