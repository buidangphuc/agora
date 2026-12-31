"use client";

import { useAsyncAction } from "@fe-platform/ui";
import { useRouter } from "next/navigation";
import React, { useState } from "react";

import { ReviewModal } from "@/features/review/ReviewModal";
import { Button, type ButtonVariant } from "@fe-platform/ui/adapters/Button";
import { Modal } from "@fe-platform/ui/adapters/Modal";
import { Select } from "@fe-platform/ui/adapters/Select";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { ReturnRequestModal } from "./ReturnRequestModal";
import { useReturnState } from "./ReturnState";
import { cancelOrderAction, reorderAction } from "./actions";
import { CANCEL_REASONS } from "./domain/cancelReasons";
import { refundPartsText } from "./domain/refundParts";
import { returnLimit } from "./domain/returnLimit";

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
  /** The order value, money and xu: the limit of a return. */
  orderTotal: number;
  directRefunded?: number;
  money?: number;
  xu?: number;
  /** Money comes back only for an order that was paid. */
  paid?: boolean;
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
  orderTotal,
  directRefunded,
  money = orderTotal,
  xu = 0,
  paid = false,
  primaryReorder = false,
  canCancel,
  canReturn,
}: OrderActionsProps) {
  const toast = useToast();
  const reorder = useReorder(orderId);
  const [cancelOpen, setCancelOpen] = useState(false);
  const [reason, setReason] = useState(CANCEL_REASONS[0].value);
  const { isRunning: cancelling, run: runCancel } = useAsyncAction();
  const [returnOpen, setReturnOpen] = useState(false);
  const [returns, addReturn] = useReturnState();

  const busy = reorder.pending || cancelling;
  const limit = returnLimit(orderTotal, returns, directRefunded);
  const cancelBack = refundPartsText({ money: paid ? money : 0, xu });

  function closeCancel() {
    if (!cancelling) setCancelOpen(false);
  }

  function confirmCancel() {
    if (cancelling) return;
    void runCancel(async () => {
      const res = await cancelOrderAction(orderId, reason);
      if (res.ok) {
        toast.success("Đã hủy đơn hàng thành công.");
        setCancelOpen(false);
      } else {
        toast.error(res.error);
      }
    });
  }

  return (
    <>
      <Button
        variant={primaryReorder ? "primary" : "outline"}
        size={primaryReorder ? "md" : "sm"}
        fullWidth="mobile"
        isLoading={reorder.pending}
        disabled={cancelling}
        onClick={reorder.reorder}
      >
        Mua lại
      </Button>

      {canReturn && limit > 0 && (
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

      <Modal
        isOpen={cancelOpen}
        onClose={closeCancel}
        size="sm"
        title="Hủy đơn hàng"
        description="Hệ thống sẽ hoàn lại tồn kho cho người bán. Vui lòng chọn lý do hủy."
        footer={
          <>
            <Button
              variant="outline"
              disabled={cancelling}
              onClick={closeCancel}
            >
              Không hủy
            </Button>
            <Button
              variant="danger"
              data-testid="cancel-confirm"
              isLoading={cancelling}
              onClick={confirmCancel}
            >
              Xác nhận hủy đơn
            </Button>
          </>
        }
      >
        {cancelBack !== "" && (
          <p className="mb-4 text-sm text-text-primary">{cancelBack}</p>
        )}
        <Select
          label="Lý do hủy đơn"
          value={reason}
          disabled={cancelling}
          options={CANCEL_REASONS.map(({ value, label }) => ({ value, label }))}
          onChange={(e) => setReason(e.target.value)}
        />
      </Modal>

      <ReturnRequestModal
        isOpen={returnOpen}
        onClose={() => setReturnOpen(false)}
        orderId={orderId}
        orderTotal={orderTotal}
        limit={limit}
        money={money}
        xu={xu}
        onCreated={addReturn}
      />
    </>
  );
}
