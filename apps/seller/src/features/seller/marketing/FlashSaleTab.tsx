"use client";

import { formatDateTime } from "@/domain/dateTime";
import type { MyCampaignRow } from "@/lib/gateway/promotion";
import { CampaignStatus } from "@fe-platform/contract/platform/promotion/v1/promotion_pb";
import { labelOf } from "@fe-platform/contract/views/labels";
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
import { cancelCampaignAction } from "../actions";
import { FlashSaleForm } from "./FlashSaleForm";

const MEANINGS: Partial<Record<CampaignStatus, StatusMeaning>> = {
  [CampaignStatus.SCHEDULED]: "waiting",
  [CampaignStatus.ACTIVE]: "running",
  [CampaignStatus.ENDED]: "done",
  [CampaignStatus.CANCELLED]: "stopped",
};

export function FlashSaleTab({
  rows,
  titles,
}: {
  rows: MyCampaignRow[];
  titles: Record<string, string>;
}) {
  const router = useRouter();
  const [target, setTarget] = useState<string | null>(null);
  const toast = useToast();

  async function confirm(): Promise<ConfirmResult> {
    if (!target) return { ok: true };
    const res = await cancelCampaignAction(target);
    if (!res.ok) {
      router.refresh();
      return { ok: false, error: res.error };
    }
    toast.success("Đã hủy flash sale");
    router.refresh();
    return { ok: true };
  }

  return (
    <div className="space-y-6">
      <Card>
        <CardHeader>
          <CardTitle>Tạo flash sale</CardTitle>
        </CardHeader>
        <CardContent>
          <FlashSaleForm />
        </CardContent>
      </Card>
      {rows.length === 0 ? (
        <Empty description="Shop chưa có flash sale nào." />
      ) : (
        <ul data-testid="marketing-list" className="space-y-3">
          {rows.map((r) => (
            <li
              key={r.id}
              data-testid="campaign-row"
              className="flex flex-col gap-2 rounded-lg border border-border-subtle p-3 sm:flex-row sm:items-center sm:justify-between"
            >
              <div className="space-y-1">
                <p className="font-medium">
                  <span>{titles[r.listingId] ?? r.listingId}</span>
                </p>
                <p className="text-sm text-text-secondary">
                  {formatMoney(r.salePrice)} · {formatDateTime(r.startsAt)} –{" "}
                  {formatDateTime(r.endsAt)}
                  {r.perBuyerLimit > 0 &&
                    ` · Tối đa ${r.perBuyerLimit} sản phẩm mỗi người`}
                </p>
              </div>
              <div className="flex flex-wrap items-center gap-3">
                <StatusTag meaning={MEANINGS[r.status] ?? "stopped"}>
                  {labelOf("campaignStatus", CampaignStatus[r.status])}
                </StatusTag>
                <span>{r.soldText}</span>
                {r.status === CampaignStatus.SCHEDULED && (
                  <Button variant="outline" onClick={() => setTarget(r.id)}>
                    Hủy
                  </Button>
                )}
              </div>
            </li>
          ))}
        </ul>
      )}
      <ConfirmDialog
        isOpen={target !== null}
        title="Hủy flash sale này?"
        consequence="Flash sale sắp diễn ra sẽ bị hủy."
        confirmText="Hủy flash sale"
        tone="danger"
        onClose={() => setTarget(null)}
        onConfirm={confirm}
      />
    </div>
  );
}
