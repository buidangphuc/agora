"use client";

import { FailureState } from "@/components/ReadFailure";
import { useRouteRetry } from "@/lib/useRouteRetry";

export default function CheckoutError({
  reset,
}: {
  error: Error & { digest?: string };
  reset: () => void;
}) {
  const retry = useRouteRetry(reset);
  return (
    <section className="mx-auto w-full max-w-xl py-6 md:py-10">
      <FailureState
        title="Không thể tải trang thanh toán"
        message="Đã có lỗi xảy ra. Giỏ hàng của bạn không bị thay đổi."
        onRetry={retry}
      />
    </section>
  );
}
