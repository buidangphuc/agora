"use client";

import { FailureState } from "@/components/ReadFailure";
import { useRouteRetry } from "@/lib/useRouteRetry";

/** Route error boundary for the order list: an Alert with a retry action. */
export default function OrdersError({
  reset,
}: {
  error: Error & { digest?: string };
  reset: () => void;
}) {
  const retry = useRouteRetry(reset);
  return (
    <section className="mx-auto w-full max-w-4xl py-4 md:py-8">
      <FailureState
        title="Không tải được đơn hàng"
        message="Đã có lỗi xảy ra. Vui lòng thử lại."
        onRetry={retry}
      />
    </section>
  );
}
