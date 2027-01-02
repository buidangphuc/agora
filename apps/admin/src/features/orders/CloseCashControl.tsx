"use client";

import { CaseCloseReason } from "@fe-platform/contract/platform/order/v1/order_pb";
import { Button } from "@fe-platform/ui/adapters/Button";
import { ConfirmDialog } from "@fe-platform/ui/adapters/ConfirmDialog";
import { type Reason, ReasonField } from "@fe-platform/ui/adapters/ReasonField";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { useState } from "react";

import { reasonOptions } from "@/domain/reasonCodes";

import { closeCashClaimAction } from "./actions";
import { CASH_NOTE_MAX } from "./domain/orderRules";

const TITLE = "Đóng khoản tiền mặt";
const CODES = reasonOptions(CaseCloseReason, "caseCloseReason");
const NONE: Reason = { code: "", note: "" };

export function CloseCashControl({ returnId }: { returnId: string }) {
  const [open, setOpen] = useState(false);
  const [reason, setReason] = useState(NONE);
  const toast = useToast();
  const complete =
    reason.code !== "" &&
    (Number(reason.code) !== CaseCloseReason.OTHER ||
      reason.note.trim() !== "");

  return (
    <>
      <Button
        type="button"
        variant="secondary"
        onClick={() => {
          setReason(NONE);
          setOpen(true);
        }}
        data-testid="undo-action-close-cash"
      >
        {TITLE}
      </Button>
      <ConfirmDialog
        isOpen={open}
        onClose={() => setOpen(false)}
        title={TITLE}
        consequence="Người mua sẽ không còn được xác nhận khoản này. Không thể hoàn tác."
        confirmText="Xác nhận"
        disabled={!complete}
        onConfirm={async () => {
          const res = await closeCashClaimAction(
            returnId,
            Number(reason.code),
            reason.note,
          );
          if (res.ok) toast.success(res.data.message);
          else toast.error(res.error);
          return res;
        }}
      >
        <ReasonField
          codes={CODES}
          otherValue={String(CaseCloseReason.OTHER)}
          noteLimit={CASH_NOTE_MAX}
          value={reason}
          onValueChange={setReason}
        />
      </ConfirmDialog>
    </>
  );
}
