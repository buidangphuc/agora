"use server";

import { errorText } from "@fe-platform/contract/views/refusals";
import { validatePhone } from "@fe-platform/session/credentials";
import { revalidatePath } from "next/cache";

import { type ActionResult, fail, ok } from "@/lib/action-result";
import {
  type AddressInput,
  type ViewAddress,
  createAddress,
  deleteAddress,
  setDefaultAddress,
  updateAddress,
} from "@/lib/gateway/addresses";
import { validateAddress } from "./domain/validation";

function readAddressInput(formData: FormData): AddressInput {
  return {
    recipientName: String(formData.get("recipientName") ?? "").trim(),
    phone: String(formData.get("phone") ?? "").trim(),
    street: String(formData.get("street") ?? "").trim(),
    province: Number(formData.get("province")) || 0,
    wardCode: String(formData.get("wardCode") ?? "").trim(),
    isDefault:
      formData.get("isDefault") === "on" ||
      formData.get("isDefault") === "true",
  };
}

function isComplete(input: AddressInput): boolean {
  return Boolean(
    input.recipientName &&
      input.phone &&
      input.street &&
      input.province &&
      input.wardCode,
  );
}

function revalidateAddresses() {
  revalidatePath("/account/addresses");
  revalidatePath("/checkout");
}

export async function createAddressAction(
  formData: FormData,
): Promise<ActionResult<ViewAddress>> {
  const input = readAddressInput(formData);
  if (!isComplete(input)) {
    return fail("Vui lòng điền đầy đủ các trường bắt buộc.");
  }
  const invalid = Object.values(validateAddress(formData, validatePhone))[0];
  if (invalid) return fail(invalid);
  try {
    const address = await createAddress(input);
    revalidateAddresses();
    return ok(address);
  } catch (err) {
    return fail(errorText(err, "buyer"));
  }
}

export async function updateAddressAction(
  id: string,
  formData: FormData,
): Promise<ActionResult<ViewAddress>> {
  const input = readAddressInput(formData);
  if (!isComplete(input)) {
    return fail("Vui lòng điền đầy đủ các trường bắt buộc.");
  }
  const invalid = Object.values(validateAddress(formData, validatePhone))[0];
  if (invalid) return fail(invalid);
  try {
    const address = await updateAddress(id, input);
    revalidateAddresses();
    return ok(address);
  } catch (err) {
    return fail(errorText(err, "buyer"));
  }
}

export async function deleteAddressAction(id: string): Promise<ActionResult> {
  try {
    await deleteAddress(id);
    revalidateAddresses();
    return ok();
  } catch (err) {
    return fail(errorText(err, "buyer"));
  }
}

export async function setDefaultAddressAction(
  id: string,
): Promise<ActionResult> {
  try {
    await setDefaultAddress(id);
    revalidateAddresses();
    return ok();
  } catch (err) {
    return fail(errorText(err, "buyer"));
  }
}
