"use client";

import { formatDateTime } from "@/domain/dateTime";
import type { MyCampaignRow } from "@/lib/gateway/promotion";
import { CampaignStatus } from "@fe-platform/contract/platform/promotion/v1/promotion_pb";
import { labelOf } from "@fe-platform/contract/views/labels";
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
import { cancelCampaignAction } from "../actions";
import { ConfirmDialog } from "./ConfirmDialog";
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
  const [error, setError] = useState("");
  const { isRunning: pending, run } = useAsyncAction();

  async function confirm() {
    if (!target) return;
    const ran = await run(() => cancelCampaignAction(target));
    if (!ran.ok) return;
    const res = ran.value;
    setTarget(null);
    if (res.ok) {
      setError("");
    } else {
      setError(res.error);
    }
    router.refresh();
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
      {error && <Alert type="error" description={error} />}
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
                    Huỷ
                  </Button>
                )}
              </div>
            </li>
          ))}
        </ul>
      )}
      <ConfirmDialog
        open={target !== null}
        title="Huỷ flash sale này?"
        description="Flash sale sắp diễn ra sẽ bị huỷ."
        pending={pending}
        onConfirm={confirm}
        onCancel={() => setTarget(null)}
      />
    </div>
  );
}
