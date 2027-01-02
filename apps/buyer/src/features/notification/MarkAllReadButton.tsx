"use client";

import { ActionError } from "@/components/ActionError";

import { useAsyncAction } from "@fe-platform/ui";
import { Button } from "@fe-platform/ui/adapters/Button";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { useState } from "react";
import { markAllNotificationsReadAction } from "./actions";

export function MarkAllReadButton() {
  const { isRunning: pending, run } = useAsyncAction();
  const toast = useToast();

  const [failure, setFailure] = useState("");

  function markAll() {
    setFailure("");
    void run(async () => {
      const res = await markAllNotificationsReadAction();
      if (res.ok) toast.success("Đã đánh dấu tất cả thông báo là đã đọc.");
      else setFailure(res.error);
    });
  }

  return (
    <div className="flex flex-col items-end gap-1">
      <Button
        size="sm"
        variant="outline"
        isLoading={pending}
        disabled={pending}
        onClick={markAll}
      >
        Đánh dấu tất cả đã đọc
      </Button>
      <ActionError message={failure} />
    </div>
  );
}
