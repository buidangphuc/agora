"use client";

import type { PaymentMethod } from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { useAsyncAction } from "@fe-platform/ui";
import { useRouter } from "next/navigation";
import React, { useState } from "react";

import { ReviewModal } from "@/features/review/ReviewModal";
import { Button, type ButtonVariant } from "@fe-platform/ui/adapters/Button";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { CancelDialog } from "./CancelDialog";
import { ReturnRequestModal } from "./ReturnRequestModal";
import { reorderAction } from "./actions";

/** Re-adds the order's items to the cart, then goes to /cart. */
function useReorder(orderId: string) {
  const toast = useToast();
  const router = useRouter();
  const { isRunning: pending, run } = useAsyncAction();
  function reorder() {
    if (pending) return;
    void run(async () => {
      const res = await reorderAction(orderId);
      if (res.ok) {
        toast.success("Đã thêm lại sản phẩm vào giỏ hàng.");
        router.push("/cart");
      } else {
        toast.error(res.error);
      }
    });
  }
  return { pending, reorder };
}

/** "Mua lại" on its own (used by the timeline failure alert). */
export function ReorderButton({
  orderId,
  variant = "primary",
  size = "sm",
}: {
  orderId: string;
  variant?: ButtonVariant;
  size?: "xs" | "sm" | "md";
}) {
  const { pending, reorder } = useReorder(orderId);
  return (
    <Button variant={variant} size={size} isLoading={pending} onClick={reorder}>
      Mua lại
    </Button>
  );
}

/** "Đánh giá" for one item of a completed order; opens the existing ReviewModal. */
export function ReviewButton({
  listingId,
  orderId,
  productTitle,
}: {
  listingId: string;
  orderId: string;
  productTitle: string;
}) {
  const [open, setOpen] = useState(false);
  return (
    <>
      <Button variant="outline" size="xs" onClick={() => setOpen(true)}>
        Đánh giá
      </Button>
      {open && (
        <ReviewModal
          listingId={listingId}
          orderId={orderId}
          productTitle={productTitle}
          onClose={() => setOpen(false)}
        />
      )}
    </>
  );
}

export interface OrderActionsProps {
  orderId: string;
  method: PaymentMethod;
  /** Detail header: "Mua lại" is the primary action; list rows use outline. */
  primaryReorder?: boolean;
  canCancel: boolean;
  canReturn: boolean;
}

/**
 * Reorder, cancel (confirmation Modal) and return (request Modal) triggers.
 * Renders a fragment of buttons so the parent decides the layout. While one
 * action is pending the others are disabled and the Modals cannot be dismissed.
 */
export function OrderActions({
  orderId,
  method,
  primaryReorder = false,
  canCancel,
  canReturn,
}: OrderActionsProps) {
  const reorder = useReorder(orderId);
  const [cancelOpen, setCancelOpen] = useState(false);
  const cancel = useAsyncAction();
  const [returnOpen, setReturnOpen] = useState(false);

  const busy = reorder.pending || cancel.isRunning;

  return (
    <>
      <Button
        variant={primaryReorder ? "primary" : "outline"}
        size={primaryReorder ? "md" : "sm"}
        fullWidth="mobile"
        isLoading={reorder.pending}
        disabled={cancel.isRunning}
        onClick={reorder.reorder}
      >
        Mua lại
      </Button>

      {canReturn && (
        <Button
          variant="outline"
          size={primaryReorder ? "md" : "sm"}
          fullWidth="mobile"
          disabled={busy}
          onClick={() => setReturnOpen(true)}
        >
          Yêu cầu trả hàng
        </Button>
      )}

      {canCancel && (
        <Button
          variant="outline"
          size={primaryReorder ? "md" : "sm"}
          fullWidth="mobile"
          disabled={busy}
          onClick={() => setCancelOpen(true)}
        >
          Hủy đơn
        </Button>
      )}

      <CancelDialog
        isOpen={cancelOpen}
        onClose={() => setCancelOpen(false)}
        orderId={orderId}
        method={method}
        action={cancel}
      />

      <ReturnRequestModal
        isOpen={returnOpen}
        onClose={() => setReturnOpen(false)}
        orderId={orderId}
      />
    </>
  );
}
