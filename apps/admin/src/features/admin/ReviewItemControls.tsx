"use client";

import { FIELD_LIMITS } from "@fe-platform/contract/field-limits";
import { ReviewRejectReason } from "@fe-platform/contract/platform/eval/v1/eval_pb";
import { useAsyncAction } from "@fe-platform/ui";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { ConfirmDialog } from "@fe-platform/ui/adapters/ConfirmDialog";
import { type Reason, ReasonField } from "@fe-platform/ui/adapters/ReasonField";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { useState } from "react";

import { reasonOptions } from "@/domain/reasonCodes";
import type { ReviewItemView } from "@/lib/gateway/eval";

import { resolveReviewItemAction } from "./reviewItemActions";

const CODES = reasonOptions(ReviewRejectReason, "reviewRejectReason");
const NONE: Reason = { code: "", note: "" };

export function ReviewItemControls({
  item,
  onResolved,
}: {
  item: ReviewItemView;
  onResolved: (id: string) => void;
}) {
  const [rejecting, setRejecting] = useState(false);
  const [reason, setReason] = useState(NONE);
  const [error, setError] = useState("");
  const { isRunning: pending, run } = useAsyncAction();
  const toast = useToast();
  const complete =
    reason.code !== "" &&
    (Number(reason.code) !== ReviewRejectReason.OTHER ||
      reason.note.trim() !== "");

  function done(message: string) {
    toast.success(message);
    onResolved(item.itemId);
  }

  async function approve() {
    setError("");
    const ran = await run(() =>
      resolveReviewItemAction(
        item.itemId,
        "pass",
        ReviewRejectReason.UNSPECIFIED,
        "",
      ),
    );
    if (!ran.ok) return;
    if (ran.value.ok) done(ran.value.message);
    else setError(ran.value.error);
  }

  return (
    <div className="space-y-2">
      <div className="flex gap-2">
        <Button size="sm" onClick={approve} disabled={pending}>
          Duyệt
        </Button>
        <Button
          size="sm"
          variant="outline"
          onClick={() => {
            setError("");
            setRejecting(true);
          }}
          disabled={pending}
        >
          Từ chối
        </Button>
      </div>
      {error ? <Alert type="error" description={error} /> : null}
      <ConfirmDialog
        isOpen={rejecting}
        onClose={() => setRejecting(false)}
        title="Từ chối câu trả lời"
        consequence="Câu trả lời được ghi là không đạt, kèm lý do đã chọn."
        confirmText="Từ chối câu trả lời"
        tone="danger"
        disabled={!complete}
        onConfirm={async () => {
          const res = await resolveReviewItemAction(
            item.itemId,
            "fail",
            Number(reason.code),
            reason.note,
          );
          if (res.ok) done(res.message);
          return res;
        }}
      >
        <ReasonField
          codes={CODES}
          otherValue={String(ReviewRejectReason.OTHER)}
          noteLimit={FIELD_LIMITS["eval.review_note"].max}
          value={reason}
          onValueChange={setReason}
        />
      </ConfirmDialog>
    </div>
  );
}
