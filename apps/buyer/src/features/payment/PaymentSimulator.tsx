"use client";

import { useRouter } from "next/navigation";
import { useState } from "react";

import { processMockPaymentAction } from "@/features/order/actions";
import { Button } from "@fe-platform/ui/adapters/Button";
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from "@fe-platform/ui/adapters/Card";
import { Link } from "@fe-platform/ui/adapters/Link";
import { Result } from "@fe-platform/ui/adapters/Result";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";

export type SimulatorPhase = "idle" | "success" | "failed";

/**
 * Mock payment simulator. The two buttons are mutually exclusive and
 * pending-aware (both disabled while one runs). The outcome is shown as a
 * Result; a failed attempt can be retried.
 */
export function PaymentSimulator({
  orderId,
  transactionId,
  initialPhase,
  nextOrderId,
}: {
  orderId: string;
  transactionId: string;
  initialPhase: SimulatorPhase;
  nextOrderId?: string;
}) {
  const toast = useToast();
  const router = useRouter();
  const [phase, setPhase] = useState<SimulatorPhase>(initialPhase);
  const [pending, setPending] = useState<"success" | "failed" | null>(null);
  const [failure, setFailure] = useState("");

  async function simulate(success: boolean) {
    if (pending) return;
    setPending(success ? "success" : "failed");
    try {
      const res = await processMockPaymentAction(transactionId, success);
      if (res.ok) {
        toast.success("Thanh toán giả lập thành công.");
        setPhase("success");
      } else {
        setFailure(res.error);
        toast.error(res.error);
        setPhase("failed");
        router.refresh();
      }
    } catch {
      const msg = "Có lỗi xảy ra khi xử lý thanh toán giả lập.";
      setFailure(msg);
      toast.error(msg);
      setPhase("failed");
      router.refresh();
    } finally {
      setPending(null);
    }
  }

  if (phase === "success") {
    return (
      <Result
        status="success"
        title="Thanh toán thành công"
        subTitle="Đơn hàng của bạn đã được thanh toán."
        extra={
          <div className="flex flex-col gap-3 sm:flex-row sm:flex-wrap sm:justify-center">
            <Link href="/account/orders" variant="primary" fullWidth="mobile">
              Xem đơn hàng
            </Link>
            {nextOrderId ? (
              <Link
                href={`/checkout/pay/${encodeURIComponent(nextOrderId)}`}
                variant="primary"
                fullWidth="mobile"
              >
                Thanh toán đơn tiếp theo
              </Link>
            ) : null}
            <Link href="/" variant="outline" fullWidth="mobile">
              Tiếp tục mua sắm
            </Link>
          </div>
        }
      />
    );
  }

  if (phase === "failed") {
    return (
      <Result
        status="error"
        title="Thanh toán thất bại"
        subTitle={failure || "Giao dịch chưa được thanh toán."}
        extra={
          <div className="flex flex-col gap-3 sm:flex-row sm:flex-wrap sm:justify-center">
            <Button fullWidth="mobile" onClick={() => setPhase("idle")}>
              Thử lại
            </Button>
            <Link
              href={`/account/orders/${orderId}`}
              variant="outline"
              fullWidth="mobile"
            >
              Đổi phương thức
            </Link>
          </div>
        }
      />
    );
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
            onClick={() => simulate(true)}
          >
            Thanh toán thành công
          </Button>
          <Button
            size="lg"
            variant="outline"
            fullWidth
            isLoading={pending === "failed"}
            disabled={pending !== null}
            onClick={() => simulate(false)}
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
