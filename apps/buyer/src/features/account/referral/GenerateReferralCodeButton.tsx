"use client";

import { useAsyncAction } from "@fe-platform/ui";
import { Button } from "@fe-platform/ui/adapters/Button";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { ensureReferralCodeAction } from "./actions";

/**
 * Mint the caller's referral code on demand. Pending state on the button, a
 * toast at the end; the action revalidates /account/referral, which then shows
 * the code.
 */
export function GenerateReferralCodeButton() {
  const { isRunning: pending, run } = useAsyncAction();
  const toast = useToast();

  function generate() {
    void run(async () => {
      const res = await ensureReferralCodeAction();
      if (res.ok) toast.success("Đã tạo mã giới thiệu của bạn.");
      else toast.error(res.error);
    });
  }

  return (
    <Button isLoading={pending} onClick={generate}>
      Tạo mã giới thiệu
    </Button>
  );
}
