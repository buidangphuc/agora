"use client";

import { FIELD_LIMITS } from "@fe-platform/contract/field-limits";
import {
  HideReviewReason,
  UnhideReviewReason,
} from "@fe-platform/contract/platform/engagement/v1/engagement_pb";
import { Button } from "@fe-platform/ui/adapters/Button";
import { ConfirmDialog } from "@fe-platform/ui/adapters/ConfirmDialog";
import { type Reason, ReasonField } from "@fe-platform/ui/adapters/ReasonField";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { useState } from "react";

import { reasonOptions } from "@/domain/reasonCodes";

import { hideReviewAction, unhideReviewAction } from "./reviewActions";

const NONE: Reason = { code: "", note: "" };

const HIDE = {
  button: "Ẩn",
  title: "Ẩn đánh giá",
  description:
    "Đánh giá biến mất khỏi trang sản phẩm và không còn tính vào điểm. Có thể hiện lại ở mục Đã ẩn.",
  reasonLabel: "Lý do ẩn",
  tone: "danger",
  codes: reasonOptions(HideReviewReason, "hideReviewReason"),
  other: HideReviewReason.OTHER,
  action: hideReviewAction,
} as const;

const UNHIDE = {
  button: "Hiện lại",
  title: "Hiện lại đánh giá",
  description:
    "Đánh giá trở lại trang sản phẩm và lại được tính vào điểm của sản phẩm và của shop.",
  reasonLabel: "Lý do hiện lại",
  tone: "normal",
  codes: reasonOptions(UnhideReviewReason, "unhideReviewReason"),
  other: UnhideReviewReason.OTHER,
  action: unhideReviewAction,
} as const;

export function ReviewVisibilityControl({
  reviewId,
  hidden,
}: { reviewId: string; hidden: boolean }) {
  const text = hidden ? UNHIDE : HIDE;
  const [open, setOpen] = useState(false);
  const [reason, setReason] = useState(NONE);
  const toast = useToast();
  const complete =
    reason.code !== "" &&
    (Number(reason.code) !== text.other || reason.note.trim() !== "");

  return (
    <>
      <Button
        size="sm"
        variant="outline"
        onClick={() => {
          setReason(NONE);
          setOpen(true);
        }}
      >
        {text.button}
      </Button>
      <ConfirmDialog
        isOpen={open}
        onClose={() => setOpen(false)}
        title={text.title}
        consequence={text.description}
        confirmText={text.title}
        tone={text.tone}
        disabled={!complete}
        onConfirm={async () => {
          const action: (
            id: string,
            code: number,
            note: string,
          ) => ReturnType<typeof hideReviewAction> = text.action;
          const res = await action(reviewId, Number(reason.code), reason.note);
          if (res.ok) toast.success(res.message);
          return res;
        }}
      >
        <ReasonField
          label={text.reasonLabel}
          codes={text.codes}
          otherValue={String(text.other)}
          noteLimit={FIELD_LIMITS["engagement.moderation_note"].max}
          value={reason}
          onValueChange={setReason}
        />
      </ConfirmDialog>
    </>
  );
}
