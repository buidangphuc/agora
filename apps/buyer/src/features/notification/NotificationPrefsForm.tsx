"use client";

import { ActionError } from "@/components/ActionError";

import type { ViewNotificationPrefs } from "@/lib/gateway/notification";
import { useAsyncAction } from "@fe-platform/ui";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Card, CardContent, CardHeader } from "@fe-platform/ui/adapters/Card";
import { Checkbox } from "@fe-platform/ui/adapters/Checkbox";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { type FormEvent, useState } from "react";
import { updateNotificationPrefsAction } from "./actions";

// Notification categories the user can toggle. Keyed by a stable string the
// backend stores in NotificationPrefs.typeEnabled.
const TYPE_ROWS: { key: string; label: string }[] = [
  { key: "NOTIFICATION_TYPE_ORDER", label: "Cập nhật đơn hàng" },
  { key: "NOTIFICATION_TYPE_CHAT", label: "Tin nhắn từ shop" },
];

export function NotificationPrefsForm({
  initial,
}: {
  initial: ViewNotificationPrefs;
}) {
  const [enabled, setEnabled] = useState<Record<string, boolean>>(() => {
    const seed: Record<string, boolean> = {};
    for (const row of TYPE_ROWS) {
      seed[row.key] = initial.typeEnabled[row.key] ?? true;
    }
    return seed;
  });
  const { isRunning: pending, run } = useAsyncAction();
  const toast = useToast();

  const [failure, setFailure] = useState("");

  // On failure the toggles keep the unsaved values; nothing is reset here.
  function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setFailure("");
    void run(async () => {
      const res = await updateNotificationPrefsAction(enabled);
      if (res.ok) toast.success("Đã lưu tùy chọn thông báo.");
      else setFailure(res.error);
    });
  }

  return (
    <Card>
      <CardHeader>
        <div>
          <h2 className="text-base font-semibold text-text-primary">
            Tùy chọn thông báo
          </h2>
          <p className="mt-0.5 text-xs text-text-secondary">
            Chọn loại thông báo bạn muốn nhận.
          </p>
        </div>
      </CardHeader>
      <CardContent>
        <form onSubmit={save} className="space-y-4">
          <fieldset className="space-y-3">
            <legend className="sr-only">Loại thông báo</legend>
            {TYPE_ROWS.map((row) => (
              <Checkbox
                key={row.key}
                name={row.key}
                label={row.label}
                checked={enabled[row.key]}
                onCheckedChange={(v) =>
                  setEnabled((prev) => ({
                    ...prev,
                    [row.key]: v,
                  }))
                }
              />
            ))}
          </fieldset>
          <p className="text-sm text-text-secondary">
            Thông báo về tiền, hoàn và trả luôn được gửi.
          </p>

          <ActionError message={failure} />

          <Button type="submit" isLoading={pending} fullWidth="mobile">
            Lưu tùy chọn
          </Button>
        </form>
      </CardContent>
    </Card>
  );
}
