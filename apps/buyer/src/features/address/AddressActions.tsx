"use client";

import { ActionError } from "@/components/ActionError";

import { useAsyncAction } from "@fe-platform/ui";
import { useState } from "react";

import type { ViewAddress } from "@/lib/gateway/addresses";
import {
  Button,
  type ButtonProps,
  type ButtonVariant,
} from "@fe-platform/ui/adapters/Button";
import { ConfirmDialog } from "@fe-platform/ui/adapters/ConfirmDialog";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { AddressModal } from "./AddressModal";
import { deleteAddressAction, setDefaultAddressAction } from "./actions";

/** "Thêm địa chỉ mới" (header) and "Thêm địa chỉ ngay" (empty state): opens the create Modal. */
export function AddAddressButton({
  label = "Thêm địa chỉ mới",
  variant = "primary",
  fullWidth,
}: {
  label?: string;
  variant?: ButtonVariant;
  fullWidth?: ButtonProps["fullWidth"];
}) {
  const [open, setOpen] = useState(false);
  return (
    <>
      <Button
        variant={variant}
        fullWidth={fullWidth}
        onClick={() => setOpen(true)}
      >
        {label}
      </Button>
      {open && <AddressModal onClose={() => setOpen(false)} />}
    </>
  );
}

/**
 * Edit, delete and set-default for one address card. Delete asks for
 * confirmation in a Modal (no window.confirm); every action shows a pending
 * state and ends with a toast. The default address cannot be deleted or
 * re-defaulted, so it only offers "Sửa".
 */
export function AddressActions({ address }: { address: ViewAddress }) {
  const [editing, setEditing] = useState(false);
  const [confirming, setConfirming] = useState(false);
  const { isRunning: settingDefault, run: runDefault } = useAsyncAction();
  const toast = useToast();

  const [failure, setFailure] = useState("");

  async function remove() {
    const res = await deleteAddressAction(address.id);
    if (res.ok) toast.success("Đã xóa địa chỉ.");
    return res;
  }

  function makeDefault() {
    setFailure("");
    void runDefault(async () => {
      const res = await setDefaultAddressAction(address.id);
      if (res.ok) toast.success("Đã đặt làm địa chỉ mặc định.");
      else setFailure(res.error);
    });
  }

  return (
    <div className="flex flex-wrap items-center gap-2">
      <Button size="sm" variant="ghost" onClick={() => setEditing(true)}>
        Sửa
      </Button>
      {!address.isDefault && (
        <>
          <Button
            size="sm"
            variant="danger"
            onClick={() => setConfirming(true)}
          >
            Xóa
          </Button>
          <Button
            size="sm"
            variant="outline"
            isLoading={settingDefault}
            onClick={makeDefault}
          >
            Thiết lập mặc định
          </Button>
        </>
      )}

      <ActionError message={failure} />

      {editing && (
        <AddressModal address={address} onClose={() => setEditing(false)} />
      )}

      <ConfirmDialog
        isOpen={confirming}
        onClose={() => setConfirming(false)}
        title="Xóa địa chỉ?"
        consequence={`Địa chỉ của ${address.recipientName} sẽ bị xóa khỏi sổ địa chỉ. Thao tác không thể hoàn tác.`}
        confirmText="Xóa địa chỉ"
        tone="danger"
        onConfirm={remove}
      />
    </div>
  );
}
