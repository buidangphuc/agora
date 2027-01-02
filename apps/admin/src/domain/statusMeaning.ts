import { OrderStatus } from "@fe-platform/contract/platform/order/v1/order_pb";
import {
  PaymentStatus,
  ProviderRefundStatus,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";
import type { VoucherState } from "@fe-platform/contract/views/vouchers";
import type { StatusMeaning } from "@fe-platform/ui/adapters/StatusTag";

const ORDER: Partial<Record<OrderStatus, StatusMeaning>> = {
  [OrderStatus.PENDING]: "waiting",
  [OrderStatus.PAID]: "running",
  [OrderStatus.SHIPPED]: "running",
  [OrderStatus.COMPLETED]: "done",
};

const PAYMENT: Partial<Record<PaymentStatus, StatusMeaning>> = {
  [PaymentStatus.PENDING]: "waiting",
  [PaymentStatus.PAID]: "done",
  [PaymentStatus.FAILED]: "refused",
  [PaymentStatus.REFUNDED]: "done",
  [PaymentStatus.PARTIALLY_REFUNDED]: "done",
};

const REFUND: Partial<Record<ProviderRefundStatus, StatusMeaning>> = {
  [ProviderRefundStatus.REQUESTED]: "waiting",
  [ProviderRefundStatus.SENT]: "running",
  [ProviderRefundStatus.SUCCEEDED]: "done",
  [ProviderRefundStatus.FAILED]: "refused",
};

const DISPUTE: Record<string, StatusMeaning> = {
  OPEN: "waiting",
  INVESTIGATING: "running",
  RESOLVED: "done",
  REJECTED: "refused",
};

const PAYOUT: Record<string, StatusMeaning> = {
  PENDING: "waiting",
  PROCESSING: "running",
  COMPLETED: "done",
  FAILED: "refused",
  REJECTED: "refused",
};

const KYC: Record<string, StatusMeaning> = {
  PENDING: "waiting",
  VERIFIED: "done",
  REJECTED: "refused",
};

const REPORT: Record<string, StatusMeaning> = {
  open: "waiting",
  actioned: "done",
  dismissed: "stopped",
};

const CAMPAIGN: Record<string, StatusMeaning> = {
  scheduled: "waiting",
  active: "running",
  ended: "done",
};

const VOUCHER: Record<VoucherState, StatusMeaning> = {
  upcoming: "waiting",
  active: "running",
  ended: "done",
  exhausted: "done",
  stopped: "stopped",
};

const SHOP: Record<string, StatusMeaning> = {
  active: "done",
  suspended: "refused",
};

const ACCOUNT: Record<string, StatusMeaning> = {
  active: "done",
  restricted: "waiting",
  suspended: "waiting",
  banned: "refused",
};

export const orderMeaning = (status: OrderStatus): StatusMeaning =>
  ORDER[status] ?? "stopped";

export const paymentMeaning = (status: PaymentStatus): StatusMeaning =>
  PAYMENT[status] ?? "stopped";

export const refundMeaning = (status: ProviderRefundStatus): StatusMeaning =>
  REFUND[status] ?? "stopped";

export const disputeMeaning = (status: string): StatusMeaning =>
  DISPUTE[status] ?? "stopped";

export const accountMeaning = (status: string): StatusMeaning =>
  ACCOUNT[status] ?? "stopped";

export const payoutMeaning = (status: string): StatusMeaning =>
  PAYOUT[status] ?? "stopped";

export const kycMeaning = (status: string): StatusMeaning =>
  KYC[status] ?? "stopped";

export const reportMeaning = (status: string): StatusMeaning =>
  REPORT[status] ?? "stopped";

export const campaignMeaning = (status: string): StatusMeaning =>
  CAMPAIGN[status] ?? "stopped";

export const voucherMeaning = (state: VoucherState): StatusMeaning =>
  VOUCHER[state];

export const shopMeaning = (status: string): StatusMeaning =>
  SHOP[status] ?? "stopped";
