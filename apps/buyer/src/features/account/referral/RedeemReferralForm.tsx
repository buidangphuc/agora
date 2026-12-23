"use client";

import { useAsyncAction } from "@fe-platform/ui";
import { type FormEvent, useState } from "react";

import { trackEcommerce } from "@fe-platform/analytics";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Input } from "@fe-platform/ui/adapters/Input";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { redeemReferralAction } from "./actions";

const RULE_TEXT =
  "Chỉ nhập được trong 7 ngày đầu và khi bạn chưa có đơn hoàn thành.";

/**
 * Redeem someone else's referral code. A rejected code is reported twice: as an
 * error toast and as the FormItem help text (aria-invalid) under the field.
 */
export function RedeemReferralForm() {
  const [code, setCode] = useState("");
  const [error, setError] = useState("");
  const { isRunning: pending, run } = useAsyncAction();
  const toast = useToast();

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    void run(async () => {
      const res = await redeemReferralAction(code);
      if (res.ok) {
        trackEcommerce("referral_redeem");
        setCode("");
        setError("");
        toast.success("Đã ghi nhận mã giới thiệu.");
      } else {
        setError(res.error);
        toast.error(res.error);
      }
    });
  }

  return (
    <form
      onSubmit={submit}
      className="flex flex-col gap-3 sm:flex-row sm:items-start"
    >
      <div className="flex-1">
        <Input
          label="Mã của bạn bè"
          error={error || undefined}
          helperText={error ? undefined : RULE_TEXT}
          name="code"
          value={code}
          onChange={(e) => {
            setCode(e.target.value);
            if (error) setError("");
          }}
          placeholder="Nhập mã của bạn bè"
          autoComplete="off"
        />
      </div>
      <span className="sm:mt-6">
        <Button
          type="submit"
          isLoading={pending}
          disabled={!code.trim()}
          fullWidth="mobile"
        >
          Nhập mã
        </Button>
      </span>
    </form>
  );
}
