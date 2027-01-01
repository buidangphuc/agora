import {
  WalletEntryStatus,
  WalletTransactionType,
} from "../generated/platform/payment/v1/payment_pb";
import { type Language, labelOf } from "./labels";

export function ledgerTypeLabel(
  type: WalletTransactionType,
  language?: Language,
): string {
  return labelOf(
    "walletTransactionType",
    WalletTransactionType[type],
    language,
  );
}

export function ledgerStatusLabel(
  status: WalletEntryStatus,
  language?: Language,
): string {
  return labelOf("walletEntryStatus", WalletEntryStatus[status], language);
}
