"use client";

import { ActionError } from "@/components/ActionError";
import { useState } from "react";

import { Button } from "@fe-platform/ui/adapters/Button";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";

/** Copy the referral code to the clipboard. */
export function CopyCodeButton({ code }: { code: string }) {
  const toast = useToast();

  const [failure, setFailure] = useState("");

  async function copy() {
    setFailure("");
    try {
      await navigator.clipboard.writeText(code);
      toast.success("Đã sao chép mã giới thiệu.");
    } catch {
      setFailure("Không thể sao chép mã. Hãy chọn và sao chép thủ công.");
    }
  }

  return (
    <span className="inline-flex flex-col items-start gap-1">
      <Button size="sm" variant="outline" onClick={copy}>
        Sao chép
      </Button>
      <ActionError message={failure} />
    </span>
  );
}
