"use client";

import { formatDateTime } from "@/domain/dateTime";
import type { MyVoucherRow } from "@/lib/gateway/promotion";
import { DiscountType } from "@fe-platform/contract/platform/promotion/v1/promotion_pb";
import { labelOf } from "@fe-platform/contract/views/labels";
import { voucherStateText } from "@fe-platform/contract/views/vouchers";
import { formatMoney } from "@fe-platform/ui";
import { Button } from "@fe-platform/ui/adapters/Button";
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from "@fe-platform/ui/adapters/Card";
import {
  ConfirmDialog,
  type ConfirmResult,
} from "@fe-platform/ui/adapters/ConfirmDialog";
import { Empty } from "@fe-platform/ui/adapters/Empty";
import {
  type StatusMeaning,
  StatusTag,
} from "@fe-platform/ui/adapters/StatusTag";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { deactivateShopVoucherAction } from "../actions";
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
  const toast = useToast();

  async function confirm(): Promise<ConfirmResult> {
    if (!target) return { ok: true };
    const res = await deactivateShopVoucherAction(target);
    if (!res.ok) {
      return { ok: false, error: res.error };
    }
    toast.success("Đã tắt voucher");
    router.refresh();
    return { ok: true };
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
        isOpen={target !== null}
        title="Tắt voucher này?"
        consequence="Voucher sẽ không còn dùng được."
        confirmText="Tắt voucher"
        tone="danger"
        onClose={() => setTarget(null)}
        onConfirm={confirm}
      />
    </div>
  );
}
