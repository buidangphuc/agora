const TRANSFER_CODE = /^AGR[A-Z0-9]{12}$/i;
const BOOKING_ID = /^[A-Za-z0-9._:/-]{1,200}$/;

export function transferCodeError(value: string): string | null {
  const code = value.trim();
  if (!code) return "Vui lòng nhập mã chuyển khoản.";
  return TRANSFER_CODE.test(code)
    ? null
    : "Mã chuyển khoản gồm AGR và 12 chữ cái hoặc chữ số.";
}

export function bookingIdError(value: string): string | null {
  return BOOKING_ID.test(value.trim())
    ? null
    : "Dữ liệu không hợp lệ; ví không thay đổi.";
}
