import type { PayoutRow } from "@/lib/gateway/payouts";
import {
  PayoutFailure,
  PayoutRejectReason,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";

export const payoutRow = (over: Partial<PayoutRow> = {}): PayoutRow => ({
  id: "p1",
  sellerId: "seller-1",
  status: "PENDING",
  amount: 100000,
  bankCode: "VCB",
  accountNumber: "0123456789",
  accountName: "NGUYEN VAN A",
  accountErased: false,
  createdAt: "2026-12-01T17:30:00.000Z",
  approvedAt: "",
  paidAt: "",
  transferCode: "",
  failure: PayoutFailure.UNSPECIFIED,
  rejectReason: PayoutRejectReason.UNSPECIFIED,
  unclaimed: false,
  sellerBalance: 375000,
  canApprove: true,
  moneyShort: false,
  sellerBanned: false,
  xuIncome: 0,
  xuSharePercent: 0,
  needsReview: false,
  ...over,
});
