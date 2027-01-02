"use client";

import { CaseCloseReason } from "@fe-platform/contract/platform/order/v1/order_pb";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { ConfirmDialog } from "@fe-platform/ui/adapters/ConfirmDialog";
import { Link } from "@fe-platform/ui/adapters/Link";
import { type Reason, ReasonField } from "@fe-platform/ui/adapters/ReasonField";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { useState } from "react";

import { reasonOptions } from "@/domain/reasonCodes";
import { CASH_NOTE_MAX } from "@/features/orders/domain/orderRules";

import { closeDisputeHoldAction } from "./actions";
import { disputeHref } from "./domain/queues";
import { useHeldDispute } from "./useHeldDispute";

const CODES = reasonOptions(CaseCloseReason, "caseCloseReason");
const NONE: Reason = { code: "", note: "" };
const STORED =
  "Khiếu nại này đã được lưu. Hãy xử lý khiếu nại thay vì đóng khoản giữ.";
const UNCHECKED = "Chưa kiểm tra được khiếu nại. Hãy thử lại.";

export function CloseHoldControl({
  orderId,
  returnId,
  label,
}: {
  orderId: string;
  returnId: string;
  label: string;
}) {
  const [open, setOpen] = useState(false);
  const [reason, setReason] = useState(NONE);
  const [refused, setRefused] = useState("");
  const { result, again } = useHeldDispute(orderId, returnId, open);
  const toast = useToast();
  const free = result?.status === "none";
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
          setRefused("");
          setOpen(true);
        }}
        data-testid="undo-action-close-hold"
      >
        {label}
      </Button>
      <ConfirmDialog
        isOpen={open}
        onClose={() => setOpen(false)}
        title={label}
        consequence={
          free
            ? "Chưa thấy khiếu nại nào đang mở cho yêu cầu này. Tiền của người bán không còn bị giữ vì khoản này, và người mua có lại thời gian khiếu nại còn dư."
            : "Chỉ đóng được khoản giữ khi yêu cầu này không có khiếu nại đang mở."
        }
        confirmText="Xác nhận"
        disabled={!free || !complete}
        onConfirm={async () => {
          const res = await closeDisputeHoldAction(
            orderId,
            returnId,
            Number(reason.code),
            reason.note,
          );
          if (res.ok) toast.success(res.data.message);
          else {
            setRefused(res.error);
            toast.error(res.error);
            again();
          }
          return res;
        }}
      >
        {result === null ? (
          <output className="block text-sm text-text-secondary">
            Đang kiểm tra khiếu nại của đơn này.
          </output>
        ) : null}
        {result?.status === "open" ? (
          <>
            {refused === STORED ? null : <p className="text-sm">{STORED}</p>}
            <Link
              href={disputeHref(result.disputeId)}
              variant="secondary"
              size="sm"
            >
              Xem khiếu nại
            </Link>
          </>
        ) : null}
        {result?.status === "unknown" ? (
          <>
            {refused === UNCHECKED ? null : (
              <Alert type="error" description={UNCHECKED} />
            )}
            <Button type="button" variant="secondary" onClick={again}>
              Thử lại
            </Button>
          </>
        ) : null}
        {free ? (
          <ReasonField
            codes={CODES}
            otherValue={String(CaseCloseReason.OTHER)}
            noteLimit={CASH_NOTE_MAX}
            value={reason}
            onValueChange={setReason}
          />
        ) : null}
      </ConfirmDialog>
    </>
  );
}
