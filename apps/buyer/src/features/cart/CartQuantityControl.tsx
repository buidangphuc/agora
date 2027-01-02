"use client";

import { unstable_rethrow } from "next/navigation";

import { ActionError } from "@/components/ActionError";

import { useState } from "react";

import { Button } from "@fe-platform/ui/adapters/Button";
import { QuantityPicker } from "@fe-platform/ui/adapters/QuantityPicker";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { removeFromCartAction, updateCartItemAction } from "./actions";

const BUNDLE_DROPPED_NOTICE = "Combo đã bị hủy, các sản phẩm tính giá thường";

/**
 * Quantity stepper + remove for one cart row. The quantity shown is always the
 * server value (`quantity` prop): the action revalidates /cart and the RSC tree
 * re-renders; nothing is mirrored in client state, so a failed update simply
 * leaves the previous value on screen.
 */
export function CartQuantityControl({
  itemId,
  quantity,
  title,
  bundleId = "",
}: {
  itemId: string;
  quantity: number;
  title: string;
  bundleId?: string;
}) {
  const [pending, setPending] = useState<"update" | "remove" | null>(null);
  const toast = useToast();

  const [failure, setFailure] = useState("");

  async function run(
    kind: "update" | "remove",
    call: () => ReturnType<typeof updateCartItemAction>,
    successMessage?: string,
  ) {
    setPending(kind);
    setFailure("");
    try {
      const res = await call();
      if (res.ok) {
        if ("bundleDropped" in res && res.bundleDropped) {
          toast.info(BUNDLE_DROPPED_NOTICE);
        } else if (successMessage) toast.info(successMessage);
      } else {
        setFailure(res.error);
      }
    } catch (thrown) {
      unstable_rethrow(thrown);

      setFailure("Không thể cập nhật giỏ hàng. Vui lòng thử lại.");
    } finally {
      setPending(null);
    }
  }

  return (
    <div
      className="flex flex-wrap items-center gap-2"
      aria-busy={pending ? "true" : undefined}
    >
      <QuantityPicker
        size="sm"
        className="min-h-touch"
        value={quantity}
        min={1}
        disabled={pending !== null}
        label={`Số lượng: ${title}`}
        onChange={(next) =>
          run("update", () =>
            bundleId
              ? updateCartItemAction(itemId, next, bundleId)
              : updateCartItemAction(itemId, next),
          )
        }
      />
      <Button
        size="sm"
        variant="ghost"
        isLoading={pending === "remove"}
        disabled={pending !== null}
        aria-label={`Xóa ${title}`}
        onClick={() =>
          run(
            "remove",
            () =>
              bundleId
                ? removeFromCartAction(itemId, bundleId)
                : removeFromCartAction(itemId),
            "Đã xóa sản phẩm khỏi giỏ hàng.",
          )
        }
      >
        Xóa
      </Button>
      <ActionError message={failure} />
    </div>
  );
}
