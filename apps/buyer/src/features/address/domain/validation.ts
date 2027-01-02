import { FIELD_LIMITS } from "@fe-platform/contract/field-limits";
import { validatePhone } from "@fe-platform/session/credentials";

export type AddressField =
  | "recipientName"
  | "phone"
  | "street"
  | "province"
  | "wardCode";
export type AddressErrors = Partial<Record<AddressField, string>>;

const REQUIRED: [AddressField, string][] = [
  ["recipientName", "Vui lòng nhập họ và tên."],
  ["phone", "Vui lòng nhập số điện thoại."],
  ["street", "Vui lòng nhập địa chỉ chi tiết."],
  ["province", "Vui lòng chọn tỉnh / thành phố."],
  ["wardCode", "Vui lòng chọn phường / xã."],
];

const LIMITS = [
  ["recipientName", "identity.recipient_name", "Họ và tên"],
  ["street", "identity.street", "Địa chỉ"],
] as const;

/** Required, length and mobile-number checks of the address form. */
export function validateAddress(formData: FormData): AddressErrors {
  const errors: AddressErrors = {};
  for (const [field, message] of REQUIRED) {
    if (String(formData.get(field) ?? "").trim() === "") {
      errors[field] = message;
    }
  }
  const text = (field: AddressField) =>
    String(formData.get(field) ?? "").trim();
  const phone = text("phone");
  const phoneError = phone ? validatePhone(phone) : undefined;
  if (phoneError) errors.phone = phoneError;
  for (const [field, limit, name] of LIMITS) {
    const { max } = FIELD_LIMITS[limit];
    if ([...text(field)].length > max) {
      errors[field] = `${name} tối đa ${max} ký tự.`;
    }
  }
  return errors;
}

/** First invalid field in form order, for focus management. */
export function firstInvalid(errors: AddressErrors): AddressField | undefined {
  return REQUIRED.map(([field]) => field).find((field) => errors[field]);
}
