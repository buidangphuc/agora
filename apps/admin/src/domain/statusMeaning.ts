import { OrderStatus } from "@fe-platform/contract/platform/order/v1/order_pb";
import {
  PaymentStatus,
  ProviderRefundStatus,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";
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
