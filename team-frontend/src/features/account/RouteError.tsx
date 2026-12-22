"use client";

import { useRouteRetry } from "@/lib/useRouteRetry";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Result } from "@fe-platform/ui/adapters/Result";

/**
 * Route-level failure for the account screens: an error Result whose retry
 * re-renders the route segment via Next's `reset()`.
 */
export function RouteError({ reset }: { reset: () => void }) {
  const retry = useRouteRetry(reset);
  return (
    <Result
      status="error"
      title="Đã có lỗi xảy ra"
      subTitle="Không thể tải trang này. Vui lòng thử lại."
      extra={<Button onClick={retry}>Thử lại</Button>}
    />
  );
}
