"use client";

import { useRouteRetry } from "@/lib/useRouteRetry";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";

export default function CartError({
  reset,
}: {
  error: Error & { digest?: string };
  reset: () => void;
}) {
  const retry = useRouteRetry(reset);
  return (
    <section className="mx-auto w-full max-w-xl py-6 sm:py-10">
      <Alert
        type="error"
        title="Không thể tải giỏ hàng"
        description="Đã có lỗi xảy ra khi tải giỏ hàng. Vui lòng thử lại."
        action={
          <Button size="sm" variant="outline" onClick={retry}>
            Thử lại
          </Button>
        }
      />
    </section>
  );
}
