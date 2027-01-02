"use client";

import type { ViewAdCampaign } from "@/lib/gateway/promotion";
import { AdCampaignStatus } from "@fe-platform/contract/platform/promotion/v1/promotion_pb";
import { labelOf } from "@fe-platform/contract/views/labels";
import { formatMoney } from "@fe-platform/ui";
import { Button } from "@fe-platform/ui/adapters/Button";
import {
  type StatusMeaning,
  StatusTag,
} from "@fe-platform/ui/adapters/StatusTag";
import { Table, type TableColumn } from "@fe-platform/ui/adapters/Table";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { useRouter } from "next/navigation";
import { useRef, useState } from "react";

import { Alert } from "@fe-platform/ui/adapters/Alert";
import { pauseAdCampaignAction, resumeAdCampaignAction } from "./actions";

export type AdCampaignRow = ViewAdCampaign & { listingTitle?: string };

const MEANINGS: Partial<Record<AdCampaignStatus, StatusMeaning>> = {
  [AdCampaignStatus.ACTIVE]: "running",
  [AdCampaignStatus.PAUSED]: "waiting",
  [AdCampaignStatus.PAUSED_BUDGET]: "refused",
  [AdCampaignStatus.ENDED]: "stopped",
};

export function AdCampaignTable({
  campaigns,
}: {
  campaigns: AdCampaignRow[];
}) {
  const router = useRouter();
  const toast = useToast();
  const [failure, setFailure] = useState("");
  const [overrides, setOverrides] = useState<Record<string, ViewAdCampaign>>(
    {},
  );
  const [busy, setBusy] = useState<Record<string, boolean>>({});
  const inFlight = useRef(new Set<string>());

  async function act(
    id: string,
    action: typeof pauseAdCampaignAction,
    success: string,
  ) {
    if (inFlight.current.has(id)) return;
    inFlight.current.add(id);
    setFailure("");
    setBusy((b) => ({ ...b, [id]: true }));
    try {
      const res = await action(id);
      if (res.ok) {
        const next = res.data?.campaign;
        if (next) setOverrides((o) => ({ ...o, [id]: next }));
        toast.success(success);
        router.refresh();
      } else {
        setFailure(res.error);
      }
    } finally {
      inFlight.current.delete(id);
      setBusy((b) => ({ ...b, [id]: false }));
    }
  }

  const rows = campaigns.map((c) => {
    const o = overrides[c.id];
    return o ? { ...c, status: o.status } : c;
  });

  const columns: TableColumn<AdCampaignRow>[] = [
    {
      key: "listing",
      title: "Sản phẩm",
      render: (c) => c.listingTitle || c.listingId,
    },
    {
      key: "budget",
      title: "Ngân sách còn lại",
      align: "right",
      render: (c) => formatMoney(Math.max(0, c.budget - c.spent)),
    },
    {
      key: "bid",
      title: "Giá thầu",
      align: "right",
      render: (c) => formatMoney(c.bid),
    },
    {
      key: "spent",
      title: "Đã chi",
      align: "right",
      render: (c) => formatMoney(c.spent),
    },
    {
      key: "impressions",
      title: "Lượt hiển thị",
      align: "right",
      render: (c) => c.impressions,
    },
    {
      key: "clicks",
      title: "Lượt nhấp tính phí",
      align: "right",
      render: (c) => c.clicks,
    },
    {
      key: "unbilledClicks",
      title: "Lượt nhấp miễn phí",
      align: "right",
      render: (c) => c.unbilledClicks,
    },
    {
      key: "status",
      title: "Trạng thái",
      render: (c) => (
        <StatusTag meaning={MEANINGS[c.status] ?? "stopped"}>
          {labelOf("adCampaignStatus", AdCampaignStatus[c.status])}
        </StatusTag>
      ),
    },
    {
      key: "actions",
      title: "Thao tác",
      action: true,
      align: "right",
      render: (c) => {
        if (c.status === AdCampaignStatus.ACTIVE) {
          return (
            <Button
              variant="outline"
              size="sm"
              disabled={busy[c.id]}
              onClick={() =>
                act(c.id, pauseAdCampaignAction, "Đã tạm dừng chiến dịch")
              }
            >
              Tạm dừng
            </Button>
          );
        }
        if (
          c.status === AdCampaignStatus.PAUSED ||
          c.status === AdCampaignStatus.PAUSED_BUDGET
        ) {
          return (
            <Button
              variant="outline"
              size="sm"
              disabled={
                busy[c.id] || c.status === AdCampaignStatus.PAUSED_BUDGET
              }
              onClick={() =>
                act(c.id, resumeAdCampaignAction, "Đã tiếp tục chiến dịch")
              }
            >
              Tiếp tục
            </Button>
          );
        }
        return null;
      },
    },
  ];

  return (
    <>
      {failure && <Alert type="error" description={failure} />}
      <Table
        caption="Chiến dịch quảng cáo"
        columns={columns}
        dataSource={rows}
        rowKey="id"
        emptyText="Chưa có chiến dịch nào"
        stack
      />
    </>
  );
}
