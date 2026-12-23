"use client";

import { LinkButton } from "@/features/seller/LinkButton";
import { useRouteRetry } from "@/lib/useRouteRetry";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Result } from "@fe-platform/ui/adapters/Result";

/** Seller segment error boundary: retry the render, or go back to the cockpit. */
export default function SellerError({
  reset,
}: {
  error: Error & { digest?: string };
  reset: () => void;
}) {
  const retry = useRouteRetry(reset);
  return (
    <Result
      status="error"
      title="Không tải được trang này"
      subTitle="Đã có lỗi khi tải dữ liệu kênh người bán. Vui lòng thử lại."
      extra={
        <>
          <Button onClick={retry}>Thử lại</Button>
          <LinkButton href="/seller">Về Kênh người bán</LinkButton>
        </>
      }
    />
  );
}
