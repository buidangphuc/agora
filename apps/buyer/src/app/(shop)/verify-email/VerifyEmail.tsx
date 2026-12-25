"use client";

import { useAsyncAction } from "@fe-platform/ui";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Link } from "@fe-platform/ui/adapters/Link";
import { useState } from "react";

import { useFragmentToken } from "@/features/auth/useFragmentToken";
import { confirmEmailAction } from "./actions";
import { type ConfirmOutcome, REFUSED_TEXT } from "./outcome";

export function VerifyEmail() {
  const [outcome, setOutcome] = useState<ConfirmOutcome | null>(null);
  const token = useFragmentToken(setOutcome);
  const { isRunning, run } = useAsyncAction();

  if (outcome === "confirmed") {
    return (
      <div className="flex flex-col gap-4">
        <Alert type="success" description="Email đã được xác nhận." />
        <Link href="/account/security">Bảo mật tài khoản</Link>
      </div>
    );
  }

  if (token === "" || outcome === "invalid" || outcome === "taken") {
    return (
      <div className="flex flex-col gap-4">
        <Alert
          type="error"
          description={REFUSED_TEXT[outcome === "taken" ? "taken" : "invalid"]}
        />
        <Link href="/account/security">Bảo mật tài khoản</Link>
      </div>
    );
  }

  function confirm() {
    if (!token) return;
    void run(async () => {
      setOutcome(null);
      setOutcome(await confirmEmailAction(token));
    });
  }

  return (
    <div className="flex flex-col gap-4">
      {outcome === "failed" && (
        <Alert type="error" description={REFUSED_TEXT.failed} />
      )}
      <Button
        size="lg"
        fullWidth
        disabled={token === null}
        isLoading={isRunning}
        onClick={confirm}
      >
        Xác nhận email
      </Button>
    </div>
  );
}
