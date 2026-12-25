"use client";

import { ModerationReason } from "@fe-platform/contract/platform/listing/v1/listing_pb";
import { useAsyncAction } from "@fe-platform/ui";
import { useState } from "react";

import { Button } from "@fe-platform/ui/adapters/Button";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";

import { ModerateDialog } from "./ModerateDialog";
import type { QueueItem } from "./ModerationQueueView";
import { moderateListingAction } from "./moderationActions";

export function ModerationRowControls({ item }: { item: QueueItem }) {
  const [dialog, setDialog] = useState<"reject" | "ban" | null>(null);
  const { isRunning: pending, run } = useAsyncAction();
  const toast = useToast();

  async function approve() {
    if (pending) return;
    const result = await run(() =>
      moderateListingAction(
        item.id,
        "approve",
        ModerationReason.UNSPECIFIED,
        "",
      ),
    );
    if (!result.ok) return;
    const res = result.value;
    if (res.ok) toast.success(res.message);
    else toast.error(res.error);
  }

  return (
    <>
      <div className="flex gap-2">
        <Button size="sm" onClick={approve} disabled={pending}>
          Duyệt
        </Button>
        <Button size="sm" variant="outline" onClick={() => setDialog("reject")}>
          Từ chối
        </Button>
        <Button size="sm" variant="danger" onClick={() => setDialog("ban")}>
          Khóa
        </Button>
      </div>
      <ModerateDialog
        listingId={item.id}
        decision={dialog ?? undefined}
        isOpen={dialog !== null}
        onClose={() => setDialog(null)}
      />
    </>
  );
}
