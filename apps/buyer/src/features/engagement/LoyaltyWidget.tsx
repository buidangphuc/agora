"use client";

import { ActionError } from "@/components/ActionError";

import { GENERIC_ERROR_MESSAGE } from "@/lib/action-result";
import { formatXu } from "@fe-platform/ui";
import { BoxLink as Link } from "@fe-platform/ui/adapters/BoxLink";
import { useState, useTransition } from "react";

import type { ViewXu } from "@/lib/gateway/xu";
import { trackEcommerce } from "@fe-platform/analytics";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { checkInAction } from "./actions";

/** Daily check-in ("Điểm danh"): streak, xu balance and the next expiry. */
export function LoyaltyWidget({ initial }: { initial: ViewXu | null }) {
  const [account, setAccount] = useState(
    initial && { streak: initial.streak, balance: initial.balance },
  );
  const [earned, setEarned] = useState(0);
  const [pending, start] = useTransition();
  const toast = useToast();

  const [failure, setFailure] = useState("");

  function checkIn() {
    setFailure("");
    start(async () => {
      const res = await checkInAction();
      if (!res.ok || !res.result) {
        setFailure(res.message || GENERIC_ERROR_MESSAGE);
        return;
      }
      const { streak, balance, earned } = res.result;
      setAccount({ streak, balance });
      setEarned(earned);
      if (earned === 0) {
        toast.info("Hôm nay bạn đã điểm danh rồi.");
        return;
      }
      trackEcommerce(
        "daily_check_in",
        Number.isInteger(streak) && streak > 0
          ? { properties: { streak: String(streak) } }
          : {},
      );
      toast.success(`✓ Điểm danh thành công! +${formatXu(earned)}`);
    });
  }

  return (
    <section className="flex items-center justify-between gap-3 rounded-xs border border-border-warning-subtle bg-surface-warning px-4 py-3 shadow-card">
      <div className="flex items-center gap-3 text-sm">
        <span className="text-2xl">🪙</span>
        <div className="text-xs text-text-warning">
          <p className="text-sm font-bold">
            <Link href="/account/xu" className="hover:underline">
              Điểm danh nhận xu
            </Link>
          </p>
          {account ? (
            <p>
              Chuỗi ngày: <strong>{account.streak}</strong> · Số dư:{" "}
              <strong>{formatXu(account.balance)}</strong>
              {earned > 0 && (
                <span className="ml-1 text-text-success">
                  (+{earned.toLocaleString("vi-VN")})
                </span>
              )}
            </p>
          ) : (
            <p>Chưa tải được số xu</p>
          )}
          {initial && initial.nextExpiryXu > 0 ? (
            <p>
              {formatXu(initial.nextExpiryXu)} hết hạn ngày{" "}
              {initial.nextExpiryDate}
            </p>
          ) : null}
        </div>
      </div>
      <span className="relative inline-block">
        <button
          type="button"
          onClick={checkIn}
          disabled={pending}
          className="min-h-touch rounded-md bg-action-primary px-4 py-1.5 text-sm font-semibold text-text-inverse shadow-xs transition hover:opacity-90 disabled:opacity-50"
        >
          {pending ? "Đang điểm danh..." : "Điểm danh"}
        </button>
        <ActionError message={failure} floating />
      </span>
    </section>
  );
}
