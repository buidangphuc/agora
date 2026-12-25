"use client";

import { useAsyncAction } from "@fe-platform/ui";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Link } from "@fe-platform/ui/adapters/Link";
import { useState } from "react";

import { useFragmentToken } from "@/features/auth/useFragmentToken";
import { type ConfirmOutcome, confirmEmailAction } from "./actions";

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

  if (token === "" || outcome === "invalid") {
    return (
      <div className="flex flex-col gap-4">
        <Alert
          type="error"
          description="Link xác nhận không còn hiệu lực. Hãy yêu cầu link mới trong trang bảo mật tài khoản."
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
        <Alert
          type="error"
          description="Chưa xác nhận được email. Vui lòng thử lại."
        />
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
