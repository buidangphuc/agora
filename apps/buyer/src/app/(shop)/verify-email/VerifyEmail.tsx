"use client";

import { useAsyncAction } from "@fe-platform/ui";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Link } from "@fe-platform/ui/adapters/Link";
import { useEffect, useState } from "react";

import { type ConfirmOutcome, confirmEmailAction } from "./actions";

function cleanAddress(): string {
  return window.location.pathname + window.location.search;
}

export function VerifyEmail() {
  const [token, setToken] = useState<string | null>(null);
  const [outcome, setOutcome] = useState<ConfirmOutcome | null>(null);
  const { isRunning, run } = useAsyncAction();

  useEffect(() => {
    function takeToken() {
      const { hash } = window.location;
      if (hash) {
        window.history.replaceState(window.history.state, "", cleanAddress());
      }
      const found = new URLSearchParams(hash.slice(1)).get("token");
      setToken((prev) => found || (prev ?? ""));
      if (found) setOutcome(null);
    }
    takeToken();
    window.addEventListener("hashchange", takeToken);
    return () => window.removeEventListener("hashchange", takeToken);
  }, []);

  useEffect(() => {
    if (token) window.history.replaceState(null, "", cleanAddress());
  }, [token]);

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
