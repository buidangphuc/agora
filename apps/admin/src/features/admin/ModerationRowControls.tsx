"use client";

import { ModerationReason } from "@fe-platform/contract/platform/listing/v1/listing_pb";
import { useState } from "react";

import { Button } from "@fe-platform/ui/adapters/Button";
import { ConfirmDialog } from "@fe-platform/ui/adapters/ConfirmDialog";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";

import { ModerateDialog } from "./ModerateDialog";
import type { QueueItem } from "./ModerationQueueView";
import { moderateListingAction } from "./moderationActions";

export function ModerationRowControls({ item }: { item: QueueItem }) {
  const [dialog, setDialog] = useState<"reject" | "ban" | null>(null);
  const [approving, setApproving] = useState(false);
  const toast = useToast();

  return (
    <>
      <div className="flex gap-2">
        <Button size="sm" onClick={() => setApproving(true)}>
          Duyệt
        </Button>
        <Button size="sm" variant="outline" onClick={() => setDialog("reject")}>
          Từ chối
        </Button>
        <Button size="sm" variant="danger" onClick={() => setDialog("ban")}>
          Khóa
        </Button>
      </div>
      <ConfirmDialog
        isOpen={approving}
        onClose={() => setApproving(false)}
        title="Duyệt tin đăng"
        consequence="Tin đăng được bán công khai ngay khi xác nhận."
        facts={[{ label: "Tin đăng", value: item.title }]}
        confirmText="Xác nhận duyệt"
        onConfirm={async () => {
          const res = await moderateListingAction(
            item.id,
            "approve",
            ModerationReason.UNSPECIFIED,
            "",
          );
          if (res.ok) toast.success(res.message);
          return res;
        }}
      />
      {dialog ? (
        <ModerateDialog
          listingId={item.id}
          decision={dialog}
          isOpen
          onClose={() => setDialog(null)}
        />
      ) : null}
    </>
  );
}
