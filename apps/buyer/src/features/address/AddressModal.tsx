"use client";

import { FIELD_LIMITS } from "@fe-platform/contract/field-limits";
import { validatePhone } from "@fe-platform/session/credentials";
import { useAsyncAction } from "@fe-platform/ui";
import { type FormEvent, useId, useState } from "react";

import type { ViewAddress } from "@/lib/gateway/addresses";
import { AddressUnitFields } from "@fe-platform/ui/adapters/AddressUnitFields";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Checkbox } from "@fe-platform/ui/adapters/Checkbox";
import { Input } from "@fe-platform/ui/adapters/Input";
import { Modal } from "@fe-platform/ui/adapters/Modal";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { createAddressAction, updateAddressAction } from "./actions";
import {
  type AddressErrors,
  firstInvalid,
  validateAddress,
} from "./domain/validation";

/**
 * Create / edit an address in a Modal. The parent renders it only while open,
 * so it is always `isOpen`; `onClose` is called on cancel, Escape, backdrop and
 * success. Used by the address book and by checkout.
 */
export function AddressModal({
  address,
  onClose,
}: {
  address?: ViewAddress | null;
  onClose: () => void;
}) {
  const isEditing = !!address;
  const formId = useId();
  const [errors, setErrors] = useState<AddressErrors>({});
  const [formError, setFormError] = useState("");
  const [units, setUnits] = useState({
    province: address?.province ?? 0,
    wardCode: address?.wardCode ?? "",
  });
  const { isRunning: pending, run } = useAsyncAction();
  const toast = useToast();

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (pending) return;
    const form = event.currentTarget;
    const formData = new FormData(form);

    const found = validateAddress(formData, validatePhone);
    setErrors(found);
    const invalid = firstInvalid(found);
    if (invalid) {
      form
        .querySelector<HTMLInputElement>(
          `[data-address-field~="${invalid}"] input, [name="${invalid}"]:not([type="hidden"])`,
        )
        ?.focus();
      return;
    }

    setFormError("");
    void run(async () => {
      const res = address
        ? await updateAddressAction(address.id, formData)
        : await createAddressAction(formData);
      if (res.ok) {
        toast.success(
          isEditing ? "Đã cập nhật địa chỉ." : "Đã thêm địa chỉ thành công.",
        );
        onClose();
      } else {
        setFormError(res.error);
      }
    });
  }

  return (
    <Modal
      isOpen
      onClose={pending ? () => {} : onClose}
      title={isEditing ? "Chỉnh sửa địa chỉ" : "Thêm địa chỉ mới"}
      size="lg"
      footer={
        <>
          <Button variant="outline" disabled={pending} onClick={onClose}>
            Hủy
          </Button>
          <Button type="submit" form={formId} isLoading={pending}>
            {isEditing ? "Cập nhật" : "Thêm mới"}
          </Button>
        </>
      }
    >
      <form id={formId} onSubmit={submit} noValidate className="space-y-4">
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <Input
            label="Họ và tên"
            error={errors.recipientName}
            name="recipientName"
            required
            maxLength={FIELD_LIMITS["identity.recipient_name"].max}
            defaultValue={address?.recipientName}
            placeholder="VD: Nguyễn Văn A"
            autoComplete="name"
          />
          <Input
            label="Số điện thoại"
            error={errors.phone}
            name="phone"
            type="tel"
            required
            defaultValue={address?.phone}
            placeholder="VD: 0912345678"
            autoComplete="tel"
          />
        </div>

        <Input
          label="Địa chỉ chi tiết (số nhà, tên đường)"
          error={errors.street}
          name="street"
          required
          maxLength={FIELD_LIMITS["identity.street"].max}
          defaultValue={address?.street}
          placeholder="VD: 123 Đường Nguyễn Huệ"
          autoComplete="street-address"
        />

        <AddressUnitFields value={units} onChange={setUnits} errors={errors} />

        <Checkbox
          name="isDefault"
          label="Đặt làm địa chỉ mặc định"
          defaultChecked={address?.isDefault}
        />

        {formError && <Alert type="error" description={formError} />}
      </form>
    </Modal>
  );
}
