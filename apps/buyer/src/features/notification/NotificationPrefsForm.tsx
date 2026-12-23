"use client";

import type { ViewNotificationPrefs } from "@/lib/gateway/notification";
import { DigestFrequency } from "@fe-platform/contract/platform/notification/v1/notification_pb";
import { useAsyncAction } from "@fe-platform/ui";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Card, CardContent, CardHeader } from "@fe-platform/ui/adapters/Card";
import { Checkbox } from "@fe-platform/ui/adapters/Checkbox";
import { FormItem } from "@fe-platform/ui/adapters/FormItem";
import { Select } from "@fe-platform/ui/adapters/Select";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { type FormEvent, useState } from "react";
import { updateNotificationPrefsAction } from "./actions";

// Notification categories the user can toggle. Keyed by a stable string the
// backend stores in NotificationPrefs.typeEnabled.
const TYPE_ROWS: { key: string; label: string }[] = [
  { key: "NOTIFICATION_TYPE_ORDER", label: "Cập nhật đơn hàng" },
  { key: "NOTIFICATION_TYPE_CHAT", label: "Tin nhắn từ shop" },
];

const DIGEST_OPTIONS = [
  { value: String(DigestFrequency.OFF), label: "Tắt (thông báo tức thời)" },
  { value: String(DigestFrequency.DAILY), label: "Tổng hợp hằng ngày" },
  { value: String(DigestFrequency.WEEKLY), label: "Tổng hợp hằng tuần" },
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
  const [digest, setDigest] = useState<DigestFrequency>(initial.digestFreq);
  const { isRunning: pending, run } = useAsyncAction();
  const toast = useToast();

  // On failure the toggles keep the unsaved values; nothing is reset here.
  function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    void run(async () => {
      const res = await updateNotificationPrefsAction(enabled, digest);
      if (res.ok) toast.success("Đã lưu tùy chọn thông báo.");
      else toast.error(res.error);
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
            Chọn loại thông báo bạn muốn nhận và tần suất tổng hợp.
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

          <Select
            label="Tần suất tổng hợp"
            name="digest"
            value={String(digest)}
            onChange={(e) =>
              setDigest(Number(e.target.value) as DigestFrequency)
            }
            options={DIGEST_OPTIONS}
          />

          <Button type="submit" isLoading={pending} fullWidth="mobile">
            Lưu tùy chọn
          </Button>
        </form>
      </CardContent>
    </Card>
  );
}
