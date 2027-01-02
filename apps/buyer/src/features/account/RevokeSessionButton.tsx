"use client";

import { useState } from "react";

import { Button } from "@fe-platform/ui/adapters/Button";
import { ConfirmDialog } from "@fe-platform/ui/adapters/ConfirmDialog";
import { Tag } from "@fe-platform/ui/adapters/Tag";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { revokeSessionAction } from "./actions";

/**
 * Revoke one active session. Asks for confirmation in a Modal, shows a pending
 * state on the confirm button and ends with a toast; the Server Action
 * revalidates /account/security, which then renders the row as revoked.
 */
export function RevokeSessionButton({
  sessionId,
  device,
}: {
  sessionId: string;
  device?: string;
}) {
  const [open, setOpen] = useState(false);
  const [revoked, setRevoked] = useState(false);
  const toast = useToast();

  async function revoke() {
    const res = await revokeSessionAction(sessionId);
    if (res.ok) {
      setRevoked(true);
      toast.success("Đã thu hồi phiên đăng nhập.");
    }
    return res;
  }

  if (revoked) return <Tag>Đã thu hồi</Tag>;

  return (
    <>
      <Button size="sm" variant="danger" onClick={() => setOpen(true)}>
        Thu hồi
      </Button>
      <ConfirmDialog
        isOpen={open}
        onClose={() => setOpen(false)}
        title="Thu hồi phiên đăng nhập?"
        consequence={`${device ? `Thiết bị ${device}` : "Thiết bị này"} sẽ bị đăng xuất khỏi tài khoản và phải đăng nhập lại để tiếp tục.`}
        confirmText="Thu hồi phiên"
        tone="danger"
        onConfirm={revoke}
      />
    </>
  );
}
