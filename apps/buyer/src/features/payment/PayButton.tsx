"use client";

import { ActionError } from "@/components/ActionError";

import { GENERIC_ERROR_MESSAGE } from "@/lib/action-result";
import { unstable_rethrow, useRouter } from "next/navigation";
import { useState, useTransition } from "react";

import { Button } from "@fe-platform/ui/adapters/Button";
import { Link } from "@fe-platform/ui/adapters/Link";
import { Result } from "@fe-platform/ui/adapters/Result";

import { PaidResult } from "./PaymentOutcome";
import { startPaymentAction } from "./actions";

export function PayButton({
  orderId,
  orderIds,
}: {
  orderId: string;
  orderIds: string[];
}) {
  const router = useRouter();
  const [pending, startPay] = useTransition();
  const [paid, setPaid] = useState(false);
  const [refusal, setRefusal] = useState("");

  const [failure, setFailure] = useState("");

  async function pay() {
    setFailure("");
    try {
      const res = await startPaymentAction(orderIds);
      if (!res.ok) {
        if (res.refused) {
          setRefusal(res.error);
          return;
        }
        setFailure(res.error);
        router.refresh();
      } else if ("paid" in res) {
        setPaid(true);
      } else if (res.next.startsWith("/")) {
        router.push(res.next);
      } else {
        window.location.assign(res.next);
      }
    } catch (thrown) {
      unstable_rethrow(thrown);

      setFailure(GENERIC_ERROR_MESSAGE);
      router.refresh();
    }
  }

  if (paid) return <PaidResult />;
  if (refusal) {
    return (
      <Result
        status="warning"
        title={refusal}
        extra={
          <Link
            href={`/account/orders/${encodeURIComponent(orderId)}`}
            variant="primary"
          >
            Xem đơn hàng
          </Link>
        }
      />
    );
  }
  return (
    <div className="space-y-3">
      <ActionError message={failure} />
      <Button
        size="lg"
        fullWidth
        isLoading={pending}
        onClick={() => startPay(pay)}
      >
        Thanh toán
      </Button>
      <Link href="/account/orders" variant="ghost" size="sm" fullWidth>
        Bỏ qua và thanh toán sau
      </Link>
    </div>
  );
}
