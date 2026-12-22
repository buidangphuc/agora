"use client";

import { useAsyncAction } from "@fe-platform/ui";
import { Button } from "@fe-platform/ui/adapters/Button";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { clearCartAction } from "./actions";

export function ClearCartButton() {
  const clear = useAsyncAction();
  const toast = useToast();

  async function handleClear() {
    if (!window.confirm("Bạn có chắc muốn xóa tất cả sản phẩm trong giỏ?")) {
      return;
    }
    await clear.run(async () => {
      try {
        const res = await clearCartAction();
        if (res.ok) toast.info("Đã làm trống giỏ hàng.");
        else toast.error(res.error);
      } catch {
        toast.error("Không thể xóa giỏ hàng. Vui lòng thử lại.");
      }
    });
  }

  return (
    <Button
      variant="ghost"
      size="sm"
      isLoading={clear.isRunning}
      onClick={handleClear}
    >
      Xóa tất cả
    </Button>
  );
}
