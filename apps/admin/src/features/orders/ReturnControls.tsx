"use client";

import { ConfirmAction } from "@/features/staff/ConfirmAction";

import { decideReturnAction } from "./actions";
import type { ReturnDecision } from "./domain/orderRules";

const CHOICES: Record<
  ReturnDecision,
  { label: string; description: string; confirm: string; danger?: boolean }
> = {
  approve: {
    label: "Duyệt",
    description: "Người mua được trả hàng theo yêu cầu này.",
    confirm: "Xác nhận duyệt",
  },
  reject: {
    label: "Từ chối",
    description: "Yêu cầu trả hàng bị từ chối.",
    confirm: "Xác nhận từ chối",
    danger: true,
  },
  refund: {
    label: "Hoàn tiền",
    description:
      "Chấp nhận hoàn tiền cho yêu cầu này. Đơn trả khi nhận hàng do người bán trả tiền mặt. Không thể hoàn tác.",
    confirm: "Xác nhận hoàn tiền",
  },
};

export function ReturnControls({
  returnId,
  decisions,
}: {
  returnId: string;
  decisions: ReturnDecision[];
}) {
  return (
    <div className="flex flex-wrap gap-2">
      {decisions.map((d) => (
        <ConfirmAction
          key={d}
          label={CHOICES[d].label}
          description={CHOICES[d].description}
          confirmLabel={CHOICES[d].confirm}
          danger={CHOICES[d].danger}
          onConfirm={() => decideReturnAction(returnId, d)}
        />
      ))}
    </div>
  );
}
