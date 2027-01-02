"use client";

import { FailureState } from "@/components/ReadFailure";
import { useRouteRetry } from "@/lib/useRouteRetry";

/** Any non-NotFound failure while loading a product: a recoverable error with a retry. */
export default function ListingError({
  reset,
}: {
  error: Error & { digest?: string };
  reset: () => void;
}) {
  const retry = useRouteRetry(reset);
  return (
    <div className="mx-auto w-full max-w-xl py-12 md:py-20">
      <FailureState
        title="Không thể tải sản phẩm"
        message="Đã có lỗi khi tải trang sản phẩm. Vui lòng thử lại."
        onRetry={retry}
      />
    </div>
  );
}
