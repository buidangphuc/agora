"use client";

import { FIELD_LIMITS } from "@fe-platform/contract/field-limits";
import { ShopSuspensionReason } from "@fe-platform/contract/platform/shop/v1/shop_pb";
import { Button } from "@fe-platform/ui/adapters/Button";
import { ConfirmDialog } from "@fe-platform/ui/adapters/ConfirmDialog";
import { type Reason, ReasonField } from "@fe-platform/ui/adapters/ReasonField";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { useState } from "react";

import { reasonOptions } from "@/domain/reasonCodes";

import { setShopSuspensionAction } from "./actions";

const CODES = reasonOptions(ShopSuspensionReason, "shopSuspensionReason");
const NONE: Reason = { code: "", note: "" };

export function ShopRowControls({
  shopId,
  name,
  suspended,
}: {
  shopId: string;
  name: string;
  suspended: boolean;
}) {
  const [open, setOpen] = useState(false);
  const [reason, setReason] = useState(NONE);
  const toast = useToast();
  const label = suspended ? "Bỏ tạm dừng" : "Tạm dừng";
  const complete =
    suspended ||
    (reason.code !== "" &&
      (Number(reason.code) !== ShopSuspensionReason.OTHER ||
        reason.note.trim() !== ""));

  return (
    <>
      <Button
        size="sm"
        variant="outline"
        onClick={() => {
          setReason(NONE);
          setOpen(true);
        }}
      >
        {label}
      </Button>
      <ConfirmDialog
        isOpen={open}
        onClose={() => setOpen(false)}
        title={`${label} cửa hàng ${name}`}
        consequence={
          suspended
            ? "Sản phẩm được bán lại nếu chủ cửa hàng không đóng cửa hàng và tài khoản không bị hạn chế."
            : "Sản phẩm của cửa hàng ngừng bán cho đến khi bỏ tạm dừng. Chủ cửa hàng xem được lý do."
        }
        confirmText={label}
        tone={suspended ? "normal" : "danger"}
        disabled={!complete}
        onConfirm={async () => {
          const res = await setShopSuspensionAction(
            shopId,
            !suspended,
            Number(reason.code),
            reason.note,
          );
          if (res.ok) toast.success(res.message);
          return res;
        }}
      >
        {suspended ? null : (
          <ReasonField
            codes={CODES}
            otherValue={String(ShopSuspensionReason.OTHER)}
            noteLimit={FIELD_LIMITS["shop.suspend_note"].max}
            value={reason}
            onValueChange={setReason}
          />
        )}
      </ConfirmDialog>
    </>
  );
}
