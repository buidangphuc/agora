"use client";

import { useRouteRetry } from "@/lib/useRouteRetry";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";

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
      <Alert
        type="error"
        title="Không tải được đơn hàng"
        description="Đã có lỗi xảy ra. Vui lòng thử lại."
        action={
          <Button variant="outline" size="sm" onClick={retry}>
            Thử lại
          </Button>
        }
      />
    </section>
  );
}
