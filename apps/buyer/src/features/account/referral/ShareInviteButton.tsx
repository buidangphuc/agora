"use client";

import { unstable_rethrow } from "next/navigation";

import { ActionError } from "@/components/ActionError";

import { useAsyncAction } from "@fe-platform/ui";
import { Button } from "@fe-platform/ui/adapters/Button";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { useState } from "react";
import { createReferralInviteLinkAction } from "./actions";

const LINK_ERROR = "Không tạo được link mời. Vui lòng thử lại.";

export function ShareInviteButton({ code }: { code: string }) {
  const toast = useToast();
  const { isRunning: pending, run } = useAsyncAction();

  const [failure, setFailure] = useState("");

  function share() {
    setFailure("");
    void run(async () => {
      try {
        const res = await createReferralInviteLinkAction();
        if (!res.ok || !res.data) {
          setFailure(res.ok ? LINK_ERROR : res.error);
          return;
        }
        await navigator.clipboard.writeText(
          `${window.location.origin}/s/${res.data.shortCode}`,
        );
        toast.success("Đã sao chép link mời.");
      } catch (thrown) {
        unstable_rethrow(thrown);

        setFailure(LINK_ERROR);
      }
    });
  }

  return (
    <span className="inline-flex flex-col items-start gap-1">
      <Button size="sm" isLoading={pending} disabled={!code} onClick={share}>
        Chia sẻ link mời
      </Button>
      <ActionError message={failure} />
    </span>
  );
}
