"use client";

import { useRouter } from "next/navigation";
import { useState } from "react";

import type { CodFlagOutcomeName } from "@/lib/gateway/codFlags";
import { Button } from "@fe-platform/ui/adapters/Button";
import { ConfirmDialog } from "@fe-platform/ui/adapters/ConfirmDialog";
import { Textarea } from "@fe-platform/ui/adapters/Textarea";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";

import { resolveCodFlagAction } from "./codFlagActions";
import { COD_FLAG_NOTE_MAX } from "./domain/codFlagParams";

const DIALOGS: Record<
  CodFlagOutcomeName,
  { title: string; description: string }
> = {
  DISMISSED: {
    title: "Bỏ qua cảnh báo",
    description:
      "Số đơn được đếm lại từ đầu. Tài khoản người bán không thay đổi.",
  },
  ACTIONED: {
    title: "Đánh dấu đã xử lý",
    description:
      "Chỉ đóng cảnh báo. Hạn chế, tạm khóa hoặc cấm tài khoản ở trang Người dùng.",
  },
};

export function CodFlagRowControls({ flagId }: { flagId: string }) {
  const [outcome, setOutcome] = useState<CodFlagOutcomeName | null>(null);
  const [note, setNote] = useState("");
  const [stale, setStale] = useState(false);
  const router = useRouter();
  const toast = useToast();

  function close() {
    setOutcome(null);
    if (stale) {
      setStale(false);
      router.refresh();
    }
  }

  function show(next: CodFlagOutcomeName) {
    setNote("");
    setOutcome(next);
  }

  return (
    <>
      <div className="flex gap-2">
        <Button size="sm" onClick={() => show("ACTIONED")}>
          Đã xử lý
        </Button>
        <Button size="sm" variant="outline" onClick={() => show("DISMISSED")}>
          Bỏ qua
        </Button>
      </div>
      {outcome ? (
        <ConfirmDialog
          isOpen
          onClose={close}
          title={DIALOGS[outcome].title}
          consequence={DIALOGS[outcome].description}
          confirmText="Xác nhận"
          disabled={!note.trim()}
          onConfirm={async () => {
            const res = await resolveCodFlagAction(flagId, outcome, note);
            if (res.ok) toast.success(res.message);
            else if (res.handled) setStale(true);
            return res;
          }}
        >
          <Textarea
            label="Ghi chú"
            required
            limit={COD_FLAG_NOTE_MAX}
            value={note}
            onValueChange={setNote}
          />
        </ConfirmDialog>
      ) : null}
    </>
  );
}
