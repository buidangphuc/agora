"use client";

import { useAsyncAction } from "@fe-platform/ui";
import { Button } from "@fe-platform/ui/adapters/Button";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { createReferralInviteLinkAction } from "./actions";

const LINK_ERROR = "Không tạo được link mời. Vui lòng thử lại.";

export function ShareInviteButton({ code }: { code: string }) {
  const toast = useToast();
  const { isRunning: pending, run } = useAsyncAction();

  function share() {
    void run(async () => {
      try {
        const res = await createReferralInviteLinkAction();
        if (!res.ok || !res.data) {
          toast.error(res.ok ? LINK_ERROR : res.error);
          return;
        }
        await navigator.clipboard.writeText(
          `${window.location.origin}/s/${res.data.shortCode}`,
        );
        toast.success("Đã sao chép link mời.");
      } catch {
        toast.error(LINK_ERROR);
      }
    });
  }

  return (
    <Button size="sm" isLoading={pending} disabled={!code} onClick={share}>
      Chia sẻ link mời
    </Button>
  );
}
