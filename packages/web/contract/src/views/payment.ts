import { formatDateTime } from "../date-time";
import {
  PaymentMethod,
  type PaymentRefund,
  PaymentRefundSource,
  PaymentStatus,
  type PaymentTransaction,
  ProviderRefundStatus,
} from "../generated/platform/payment/v1/payment_pb";
import { type Language, labelOf } from "./labels";

export interface ViewPaymentRefund {
  id: string;
  source: PaymentRefundSource;
  sourceId: string;
  /** The asked order value; `amount` and `xuAmount` are what was applied (may be lower, or 0). */
  requestedAmount: number;
  amount: number;
  xuAmount: number;
  providerStatus: ProviderRefundStatus;
}

export interface ViewPaymentTransaction {
  id: string;
  orderId: string;
  buyerId: string;
  amount: number;
  currency: string;
  method: PaymentMethod;
  status: PaymentStatus;
  providerReference: string;
  createdAt: string;
  refundedAmount: number;
  xuAmount: number;
  refundedXu: number;
  refunds: ViewPaymentRefund[];
}

export function getPaymentMethodText(
  method: PaymentMethod,
  language?: Language,
): string {
  return labelOf("paymentMethod", PaymentMethod[method], language);
}

export function getPaymentStatusText(
  status: PaymentStatus,
  language?: Language,
): string {
  return labelOf("paymentStatus", PaymentStatus[status], language);
}

function mapRefund(r: PaymentRefund): ViewPaymentRefund {
  return {
    id: r.id,
    source: r.source,
    sourceId: r.sourceId,
    requestedAmount: Number(r.requestedAmount),
    amount: Number(r.amount),
    xuAmount: Number(r.xuAmount) || 0,
    providerStatus: r.providerStatus,
  };
}

export function mapTransaction(t: PaymentTransaction): ViewPaymentTransaction {
  let createdAt = "";
  if (t.createdAt) {
    createdAt = formatDateTime(Number(t.createdAt.seconds) * 1000);
  }
  return {
    id: t.id,
    orderId: t.orderId,
    buyerId: t.buyerId,
    amount: Number(t.amount),
    currency: t.currency || "VND",
    method: t.method,
    status: t.status,
    providerReference: t.providerReference,
    createdAt,
    refundedAmount: Number(t.refundedAmount),
    xuAmount: Number(t.xuAmount) || 0,
    refundedXu: Number(t.refundedXu) || 0,
    refunds: t.refunds.map(mapRefund),
  };
}
