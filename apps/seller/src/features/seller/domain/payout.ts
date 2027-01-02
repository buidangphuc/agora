import { FIELD_LIMITS } from "@fe-platform/contract/field-limits";
import {
  PayoutFailure,
  PayoutRejectReason,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { labelOf } from "@fe-platform/contract/views/labels";
import { isPayoutBank } from "@fe-platform/contract/views/payout-banks";
import type { StatusMeaning } from "@fe-platform/ui/adapters/StatusTag";

export interface BankDetails {
  bankCode: string;
  accountNumber: string;
  accountName: string;
}

export type PayoutDetails = { amount: number } & (
  | BankDetails
  | { fromPayoutId: string }
);

export type PayoutResult =
  | { ok: true }
  | { ok: false; error: string; unanswered?: true };

export type PayoutStatusName =
  | "PENDING"
  | "PROCESSING"
  | "COMPLETED"
  | "REJECTED"
  | "FAILED"
  | "UNKNOWN";

export const PAYOUT_STATUS_MEANINGS: Record<PayoutStatusName, StatusMeaning> = {
  PENDING: "waiting",
  PROCESSING: "running",
  COMPLETED: "done",
  REJECTED: "refused",
  FAILED: "refused",
  UNKNOWN: "stopped",
};

export function payoutReason(
  status: PayoutStatusName,
  failure: PayoutFailure,
  rejectReason: PayoutRejectReason,
): string | null {
  if (status === "FAILED") {
    return labelOf("payoutFailure", PayoutFailure[failure]);
  }
  if (status === "REJECTED") {
    return labelOf("payoutRejectReason", PayoutRejectReason[rejectReason]);
  }
  return null;
}

const NUMBER = FIELD_LIMITS["payment.account_number"];
const NUMBER_FORM = new RegExp(`^\\d{${NUMBER.min},${NUMBER.max}}$`);
const NAME_MAX = FIELD_LIMITS["payment.account_name"].max;

export function bankError(bankCode: string): string | null {
  return isPayoutBank(bankCode) ? null : "Chọn ngân hàng nhận tiền.";
}

export function accountNumberError(accountNumber: string): string | null {
  return NUMBER_FORM.test(accountNumber)
    ? null
    : `Số tài khoản gồm ${NUMBER.min} đến ${NUMBER.max} chữ số.`;
}

export function accountNameError(accountName: string): string | null {
  const length = accountName.trim().length;
  if (length === 0) return "Nhập tên chủ tài khoản.";
  return length > NAME_MAX
    ? `Tên chủ tài khoản tối đa ${NAME_MAX} ký tự.`
    : null;
}

export function bankDetailsError(details: BankDetails): string | null {
  return (
    bankError(details.bankCode) ??
    accountNumberError(details.accountNumber) ??
    accountNameError(details.accountName)
  );
}
