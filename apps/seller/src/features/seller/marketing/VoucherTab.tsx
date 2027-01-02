"use client";

import { formatDateTime } from "@/domain/dateTime";
import type { MyVoucherRow } from "@/lib/gateway/promotion";
import { DiscountType } from "@fe-platform/contract/platform/promotion/v1/promotion_pb";
import { labelOf } from "@fe-platform/contract/views/labels";
import { voucherStateText } from "@fe-platform/contract/views/vouchers";
import { formatMoney, useAsyncAction } from "@fe-platform/ui";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from "@fe-platform/ui/adapters/Card";
import { Empty } from "@fe-platform/ui/adapters/Empty";
import {
  type StatusMeaning,
  StatusTag,
} from "@fe-platform/ui/adapters/StatusTag";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { deactivateShopVoucherAction } from "../actions";
import { ConfirmDialog } from "./ConfirmDialog";
import { ShopVoucherForm } from "./ShopVoucherForm";

const MEANINGS: Record<MyVoucherRow["state"], StatusMeaning> = {
  upcoming: "waiting",
  active: "running",
  ended: "done",
  exhausted: "done",
  stopped: "stopped",
};

function discountText(r: MyVoucherRow): string {
  if (r.discountType === DiscountType.PERCENT) return `${r.discountValue}%`;
  if (r.discountType === DiscountType.FIXED)
    return formatMoney(r.discountValue);
  return labelOf("discountType", DiscountType[r.discountType]);
}

export function VoucherTab({ rows }: { rows: MyVoucherRow[] }) {
  const router = useRouter();
  const [target, setTarget] = useState<string | null>(null);
  const [error, setError] = useState("");
  const { isRunning: pending, run } = useAsyncAction();

  async function confirm() {
    if (!target) return;
    const ran = await run(() => deactivateShopVoucherAction(target));
    if (!ran.ok) return;
    const res = ran.value;
    setTarget(null);
    if (res.ok) {
      setError("");
      router.refresh();
    } else {
      setError(res.error);
    }
  }

  return (
    <div className="space-y-6">
      <Card>
        <CardHeader>
          <CardTitle>Tạo voucher</CardTitle>
        </CardHeader>
        <CardContent>
          <ShopVoucherForm />
        </CardContent>
      </Card>
      {error && <Alert type="error" description={error} />}
      {rows.length === 0 ? (
        <Empty description="Shop chưa có voucher nào." />
      ) : (
        <ul data-testid="marketing-list" className="space-y-3">
          {rows.map((r) => (
            <li
              key={r.id}
              data-testid="voucher-row"
              className="flex flex-col gap-2 rounded-lg border border-border-subtle p-3 sm:flex-row sm:items-center sm:justify-between"
            >
              <div className="space-y-1">
                <p className="font-medium">{r.code}</p>
                <p className="text-sm text-text-secondary">
                  {discountText(r)} · {formatDateTime(r.startsAt)} –{" "}
                  {formatDateTime(r.endsAt)}
                </p>
              </div>
              <div className="flex flex-wrap items-center gap-3">
                <StatusTag meaning={MEANINGS[r.state]}>
                  {voucherStateText(r.state)}
                </StatusTag>
                <span>{`${r.used}/${r.quota}`}</span>
                {r.active && r.state !== "ended" && (
                  <Button variant="outline" onClick={() => setTarget(r.id)}>
                    Tắt voucher
                  </Button>
                )}
              </div>
            </li>
          ))}
        </ul>
      )}
      <ConfirmDialog
        open={target !== null}
        title="Tắt voucher này?"
        description="Voucher sẽ không còn dùng được."
        pending={pending}
        onConfirm={confirm}
        onCancel={() => setTarget(null)}
      />
    </div>
  );
}
