"use client";

import { useAsyncAction } from "@fe-platform/ui";
import { Button } from "@fe-platform/ui/adapters/Button";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { markAllNotificationsReadAction } from "./actions";

export function MarkAllReadButton() {
  const { isRunning: pending, run } = useAsyncAction();
  const toast = useToast();

  function markAll() {
    void run(async () => {
      const res = await markAllNotificationsReadAction();
      if (res.ok) toast.success("Đã đánh dấu tất cả thông báo là đã đọc.");
      else toast.error(res.error);
    });
  }

  return (
    <div className="flex justify-end">
      <Button
        size="sm"
        variant="outline"
        isLoading={pending}
        disabled={pending}
        onClick={markAll}
      >
        Đánh dấu tất cả đã đọc
      </Button>
    </div>
  );
}
