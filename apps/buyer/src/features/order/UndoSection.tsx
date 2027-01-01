"use client";

import {
  UndoAction,
  UndoStage,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import type { PaymentMethod } from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { labelOf } from "@fe-platform/contract/views/labels";
import { formatMoney } from "@fe-platform/contract/views/money";
import { isKnownStage } from "@fe-platform/contract/views/undos";
import { useAsyncAction } from "@fe-platform/ui";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Empty } from "@fe-platform/ui/adapters/Empty";
import { Modal } from "@fe-platform/ui/adapters/Modal";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { UndoCard } from "@fe-platform/ui/adapters/UndoCard";
import React, { useState } from "react";

import { RetryButton } from "@/features/account/RetryButton";
import { EscalateDisputeModal } from "@/features/dispute/EscalateDisputeModal";
import { OrderDisputeList } from "@/features/dispute/OrderDisputeList";
import { isOpenDispute } from "@/features/dispute/domain/allowedActions";
import type { ViewDispute } from "@/lib/gateway/disputes";
import type { UndoList, ViewUndo } from "@/lib/gateway/undos";

import { ReturnRequestModal } from "./ReturnRequestModal";
import { confirmCashReceivedAction } from "./actions";

const MISSING_MONEY = {
  title: "Chưa nhận được tiền",
  description:
    "Báo cho Agora rằng người bán chưa trả tiền mặt cho khoản hoàn này.",
};
const REFUSED_RETURN = {
  title: "Khiếu nại lên Agora",
  description: "Mô tả vì sao bạn không đồng ý với quyết định của người bán.",
};

const CASH_STAGES: readonly UndoStage[] = [
  UndoStage.SELLER_OWES_CASH,
  UndoStage.SELLER_SAYS_PAID,
];

function claimOf(undo: ViewUndo) {
  return CASH_STAGES.includes(undo.stage) ? MISSING_MONEY : REFUSED_RETURN;
}

function ConfirmCashModal({
  undo,
  onClose,
}: {
  undo: ViewUndo;
  onClose: () => void;
}) {
  const toast = useToast();
  const { isRunning: pending, run } = useAsyncAction();

  function close() {
    if (!pending) onClose();
  }

  function confirm() {
    if (pending) return;
    void run(async () => {
      const res = await confirmCashReceivedAction(undo.orderId, undo.returnId);
      if (res.ok) toast.success("Đã xác nhận bạn đã nhận tiền.");
      else toast.error(res.error);
      onClose();
    });
  }

  return (
    <Modal
      isOpen
      onClose={close}
      size="sm"
      title="Xác nhận đã nhận tiền?"
      description={`Chỉ xác nhận khi bạn đã nhận đủ ${formatMoney(undo.money)}.`}
      footer={
        <>
          <Button variant="outline" disabled={pending} onClick={close}>
            Huỷ
          </Button>
          <Button
            data-testid="undo-action-confirm-cash-confirm"
            isLoading={pending}
            onClick={confirm}
          >
            Xác nhận đã nhận
          </Button>
        </>
      }
    >
      <p className="text-sm text-text-secondary">
        Thao tác này không thể hoàn tác.
      </p>
    </Modal>
  );
}

export function UndoSection({
  orderId,
  sellerId,
  method,
  list,
  disputes = [],
  disputesFailed = false,
}: {
  orderId: string;
  sellerId: string;
  method: PaymentMethod;
  list: UndoList;
  disputes?: ViewDispute[];
  disputesFailed?: boolean;
}) {
  const [requesting, setRequesting] = useState(false);
  const [created, setCreated] = useState<ViewDispute[]>([]);
  const [escalating, setEscalating] = useState<ViewUndo | null>(null);
  const [receiving, setReceiving] = useState<ViewUndo | null>(null);

  const allDisputes = [
    ...created.filter((c) => !disputes.some((d) => d.id === c.id)),
    ...disputes,
  ];
  const disputed = (undo: ViewUndo) =>
    allDisputes.some((d) => d.returnId === undo.returnId && isOpenDispute(d));

  const buttonsOf = (undo: ViewUndo) => {
    if (!isKnownStage(undo.stage)) return null;
    const confirm = undo.actions.includes(UndoAction.CONFIRM_CASH);
    const dispute =
      undo.actions.includes(UndoAction.DISPUTE) && !disputed(undo);
    if (!confirm && !dispute) return null;
    return (
      <>
        {confirm && (
          <Button
            data-testid="undo-action-confirm-cash"
            fullWidth="mobile"
            onClick={() => setReceiving(undo)}
          >
            {labelOf("undoAction", "CONFIRM_CASH")}
          </Button>
        )}
        {dispute && (
          <Button
            data-testid="undo-action-dispute"
            variant="outline"
            fullWidth="mobile"
            onClick={() => setEscalating(undo)}
          >
            {claimOf(undo).title}
          </Button>
        )}
      </>
    );
  };

  const requestButton = (
    <Button
      variant="outline"
      fullWidth="mobile"
      onClick={() => setRequesting(true)}
    >
      {labelOf("undoAction", "REQUEST_RETURN")}
    </Button>
  );

  return (
    <div data-testid="return-section" className="flex flex-col gap-4">
      {list.status === "unavailable" ? (
        <Alert
          type="error"
          title="Chưa tải được phần hoàn và trả."
          action={<RetryButton />}
        />
      ) : list.undos.length === 0 ? (
        <Empty
          description="Chưa có yêu cầu trả hàng hay hoàn tiền"
          action={list.canRequestReturn ? requestButton : undefined}
        />
      ) : (
        <>
          {list.undos.map((undo) => (
            <div key={undo.key} data-testid="undo-card">
              <UndoCard undo={undo} reader="buyer" method={method}>
                {buttonsOf(undo)}
              </UndoCard>
            </div>
          ))}
          {list.canRequestReturn && requestButton}
        </>
      )}

      <ReturnRequestModal
        isOpen={requesting}
        onClose={() => setRequesting(false)}
        orderId={orderId}
      />

      <OrderDisputeList disputes={allDisputes} failed={disputesFailed} />

      {receiving !== null && (
        <ConfirmCashModal undo={receiving} onClose={() => setReceiving(null)} />
      )}

      {escalating !== null && (
        <EscalateDisputeModal
          isOpen
          onClose={() => setEscalating(null)}
          orderId={orderId}
          sellerId={sellerId}
          returnId={escalating.returnId}
          {...claimOf(escalating)}
          onCreated={(d) => setCreated((cur) => [d, ...cur])}
        />
      )}
    </div>
  );
}
