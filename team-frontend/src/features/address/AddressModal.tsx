"use client";

import { useAsyncAction } from "@fe-platform/ui";
import { type FormEvent, useId, useState } from "react";

import type { ViewAddress } from "@/lib/gateway/addresses";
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
  const { isRunning: pending, run } = useAsyncAction();
  const toast = useToast();

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (pending) return;
    const form = event.currentTarget;
    const formData = new FormData(form);

    const found = validateAddress(formData);
    setErrors(found);
    const invalid = firstInvalid(found);
    if (invalid) {
      form.querySelector<HTMLInputElement>(`[name="${invalid}"]`)?.focus();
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
        toast.error(res.error);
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
          defaultValue={address?.street}
          placeholder="VD: 123 Đường Nguyễn Huệ"
          autoComplete="street-address"
        />

        <div className="grid grid-cols-1 gap-4 sm:grid-cols-3">
          <Input
            label="Phường / Xã"
            name="ward"
            defaultValue={address?.ward}
            placeholder="VD: P. Bến Nghé"
          />
          <Input
            label="Quận / Huyện"
            name="district"
            defaultValue={address?.district}
            placeholder="VD: Quận 1"
          />
          <Input
            label="Tỉnh / Thành phố"
            error={errors.city}
            name="city"
            required
            defaultValue={address?.city}
            placeholder="VD: TP. HCM"
            autoComplete="address-level1"
          />
        </div>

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
