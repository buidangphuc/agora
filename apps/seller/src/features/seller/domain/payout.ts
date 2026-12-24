export interface PayoutDetails {
  amount: number;
  bankCode: string;
  accountNumber: string;
  accountName: string;
}

export type PayoutResult =
  | { ok: true }
  | { ok: false; error: string; unanswered?: true };

export type PayoutStatusName = "PENDING" | "COMPLETED" | "REJECTED";

export const PAYOUT_STATUS_TAGS: Record<
  PayoutStatusName,
  { label: string; color: "warning" | "success" | "danger" }
> = {
  PENDING: { label: "Đang chờ", color: "warning" },
  COMPLETED: { label: "Đã chuyển tiền", color: "success" },
  REJECTED: { label: "Bị từ chối", color: "danger" },
};

export const PAYOUT_BANKS = [
  { value: "VCB", label: "Vietcombank" },
  { value: "CTG", label: "VietinBank" },
  { value: "BIDV", label: "BIDV" },
  { value: "VBA", label: "Agribank" },
  { value: "TCB", label: "Techcombank" },
  { value: "MB", label: "MB Bank" },
  { value: "ACB", label: "ACB" },
  { value: "VPB", label: "VPBank" },
  { value: "TPB", label: "TPBank" },
  { value: "STB", label: "Sacombank" },
];

export function bankName(bankCode: string): string {
  return (
    PAYOUT_BANKS.find((bank) => bank.value === bankCode)?.label ?? bankCode
  );
}

const ACCOUNT_NAME_MAX = 128;

export function bankError(bankCode: string): string | null {
  return PAYOUT_BANKS.some((bank) => bank.value === bankCode)
    ? null
    : "Chọn ngân hàng nhận tiền.";
}

export function accountNumberError(accountNumber: string): string | null {
  return /^\d{6,19}$/.test(accountNumber)
    ? null
    : "Số tài khoản gồm 6 đến 19 chữ số.";
}

export function accountNameError(accountName: string): string | null {
  const length = accountName.trim().length;
  if (length === 0) return "Nhập tên chủ tài khoản.";
  return length > ACCOUNT_NAME_MAX
    ? `Tên chủ tài khoản tối đa ${ACCOUNT_NAME_MAX} ký tự.`
    : null;
}

export function bankDetailsError(
  details: Omit<PayoutDetails, "amount">,
): string | null {
  return (
    bankError(details.bankCode) ??
    accountNumberError(details.accountNumber) ??
    accountNameError(details.accountName)
  );
}
