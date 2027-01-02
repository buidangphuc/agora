"use client";

import { useState } from "react";

import { FIELD_LIMITS } from "@fe-platform/contract/field-limits";
import {
  DECISION_REASONS,
  moderationReasonText,
} from "@fe-platform/contract/views/moderation";
import { ConfirmDialog } from "@fe-platform/ui/adapters/ConfirmDialog";
import { type Reason, ReasonField } from "@fe-platform/ui/adapters/ReasonField";
import { Select } from "@fe-platform/ui/adapters/Select";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";

import {
  type ModerateListingActionResult,
  moderateListingAction,
} from "./moderationActions";

export type FixedDecision = "reject" | "ban";

const CODES = DECISION_REASONS.map((r) => ({
  value: String(r),
  label: moderationReasonText(r),
}));
const NONE: Reason = { code: "", note: "" };

export function ModerateDialog({
  listingId,
  decision,
  isOpen,
  onClose,
  onResult,
}: {
  listingId: string;
  decision?: FixedDecision;
  isOpen: boolean;
  onClose: () => void;
  onResult?: (res: ModerateListingActionResult) => void;
}) {
  const [picked, setPicked] = useState("");
  const [reason, setReason] = useState(NONE);
  const toast = useToast();
  const chosen = decision ?? picked;

  return (
    <ConfirmDialog
      isOpen={isOpen}
      onClose={onClose}
      title="Xử lý tin đăng"
      consequence={
        decision === "ban"
          ? "Tin đăng bị khóa và người bán không sửa được nữa."
          : "Tin đăng không được bán. Người bán xem được lý do và ghi chú."
      }
      confirmText="Xác nhận"
      tone="danger"
      disabled={!chosen || !reason.code}
      onConfirm={async () => {
        const res = await moderateListingAction(
          listingId,
          chosen as FixedDecision,
          Number(reason.code),
          reason.note.trim(),
        );
        onResult?.(res);
        if (res.ok) toast.success(res.message);
        return res;
      }}
    >
      {decision ? null : (
        <Select
          label="Quyết định"
          value={picked}
          onChange={(e) => setPicked(e.target.value)}
          options={[
            { value: "", label: "Chọn quyết định" },
            { value: "reject", label: "Từ chối" },
            { value: "ban", label: "Khóa" },
          ]}
        />
      )}
      <ReasonField
        codes={CODES}
        noteLimit={FIELD_LIMITS["listing.moderation_note"].max}
        value={reason}
        onValueChange={setReason}
      />
    </ConfirmDialog>
  );
}
