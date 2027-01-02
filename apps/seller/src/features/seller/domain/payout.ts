import {
  PayoutFailure,
  PayoutRejectReason,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { labelOf } from "@fe-platform/contract/views/labels";
import { isPayoutBank } from "@fe-platform/contract/views/payout-banks";
import type { StatusMeaning } from "@fe-platform/ui/adapters/StatusTag";

export interface PayoutDetails {
  amount: number;
  bankCode: string;
  accountNumber: string;
  accountName: string;
}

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

const ACCOUNT_NAME_MAX = 128;

export function bankError(bankCode: string): string | null {
  return isPayoutBank(bankCode) ? null : "Chọn ngân hàng nhận tiền.";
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
