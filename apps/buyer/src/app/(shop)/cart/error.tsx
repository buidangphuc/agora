"use client";

import { FailureState } from "@/components/ReadFailure";
import { useRouteRetry } from "@/lib/useRouteRetry";

export default function CartError({
  reset,
}: {
  error: Error & { digest?: string };
  reset: () => void;
}) {
  const retry = useRouteRetry(reset);
  return (
    <section className="mx-auto w-full max-w-xl py-6 sm:py-10">
      <FailureState
        title="Không thể tải giỏ hàng"
        message="Đã có lỗi xảy ra khi tải giỏ hàng. Vui lòng thử lại."
        onRetry={retry}
      />
    </section>
  );
}
