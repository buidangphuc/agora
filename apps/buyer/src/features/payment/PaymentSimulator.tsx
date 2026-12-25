"use client";

import { useRouter } from "next/navigation";
import { useState } from "react";

import { Button } from "@fe-platform/ui/adapters/Button";
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from "@fe-platform/ui/adapters/Card";
import { Link } from "@fe-platform/ui/adapters/Link";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";

import { completeMockPaymentAction } from "./actions";

const SIMULATOR_FAILED = "Có lỗi xảy ra khi xử lý thanh toán giả lập.";

export function PaymentSimulator({ attemptId }: { attemptId: string }) {
  const toast = useToast();
  const router = useRouter();
  const [pending, setPending] = useState<"success" | "failed" | null>(null);

  async function complete(success: boolean) {
    if (pending) return;
    setPending(success ? "success" : "failed");
    try {
      const res = await completeMockPaymentAction(attemptId, success);
      if (res.ok) {
        router.push(res.next);
        return;
      }
      toast.error(res.error);
    } catch {
      toast.error(SIMULATOR_FAILED);
    }
    setPending(null);
  }

  return (
    <Card aria-busy={pending ? "true" : undefined}>
      <CardHeader>
        <CardTitle>Mô phỏng thanh toán</CardTitle>
      </CardHeader>
      <CardContent>
        <div className="space-y-4">
          <Button
            size="lg"
            fullWidth
            isLoading={pending === "success"}
            disabled={pending !== null}
            onClick={() => complete(true)}
          >
            Thanh toán thành công
          </Button>
          <Button
            size="lg"
            variant="outline"
            fullWidth
            isLoading={pending === "failed"}
            disabled={pending !== null}
            onClick={() => complete(false)}
          >
            Thanh toán thất bại
          </Button>
          <p className="rounded-xl bg-surface-muted px-4 py-3 text-center text-xs text-text-secondary">
            Môi trường demo: không có khoản tiền thật nào bị trừ.
          </p>
          <Link href="/account/orders" variant="ghost" size="sm" fullWidth>
            Bỏ qua và thanh toán sau
          </Link>
        </div>
      </CardContent>
    </Card>
  );
}
