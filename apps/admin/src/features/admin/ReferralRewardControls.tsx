"use client";

import { useState } from "react";

import type { RewardDecision } from "@/lib/gateway/referralRewards";
import { Button } from "@fe-platform/ui/adapters/Button";
import { ConfirmDialog } from "@fe-platform/ui/adapters/ConfirmDialog";
import { Textarea } from "@fe-platform/ui/adapters/Textarea";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";

import {
  REWARD_NOTE_MAX,
  rewardNoteError,
} from "./domain/referralRewardParams";
import { resolveReferralRewardAction } from "./referralRewardActions";

const TEXT: Record<
  RewardDecision,
  { title: string; description: string; confirm: string }
> = {
  RELEASE: {
    title: "Trả thưởng giới thiệu",
    description:
      "Thưởng được trả cho người mời ở lượt kế tiếp, theo giới hạn mỗi ngày.",
    confirm: "Xác nhận trả thưởng",
  },
  VOID: {
    title: "Hủy thưởng giới thiệu",
    description:
      "Người mời không nhận thưởng này, kể cả khi người được mời mua thêm. Thao tác không hoàn tác được.",
    confirm: "Xác nhận hủy thưởng",
  },
};

export function ReferralRewardControls({ rewardId }: { rewardId: string }) {
  const [decision, setDecision] = useState<RewardDecision>("RELEASE");
  const [isOpen, setOpen] = useState(false);
  const [note, setNote] = useState("");
  const toast = useToast();
  const text = TEXT[decision];

  function show(next: RewardDecision) {
    setDecision(next);
    setNote("");
    setOpen(true);
  }

  return (
    <>
      <div className="flex gap-2">
        <Button size="sm" onClick={() => show("RELEASE")}>
          Trả thưởng
        </Button>
        <Button size="sm" variant="outline" onClick={() => show("VOID")}>
          Hủy thưởng
        </Button>
      </div>
      <ConfirmDialog
        isOpen={isOpen}
        onClose={() => setOpen(false)}
        title={text.title}
        consequence={text.description}
        confirmText={text.confirm}
        tone={decision === "VOID" ? "danger" : "normal"}
        disabled={Boolean(rewardNoteError(note))}
        onConfirm={async () => {
          const res = await resolveReferralRewardAction(
            rewardId,
            decision,
            note.trim(),
          );
          if (res.ok) toast.success(res.message);
          return res;
        }}
      >
        <Textarea
          label="Ghi chú (không ghi thông tin cá nhân)"
          limit={REWARD_NOTE_MAX}
          required
          value={note}
          onValueChange={setNote}
        />
      </ConfirmDialog>
    </>
  );
}
