import { formatDateTime } from "../date-time";
import {
  PaymentMethod,
  type PaymentRefund,
  PaymentRefundSource,
  PaymentStatus,
  type PaymentTransaction,
  ProviderRefundStatus,
} from "../generated/platform/payment/v1/payment_pb";

export interface ViewPaymentRefund {
  id: string;
  source: PaymentRefundSource;
  sourceId: string;
  /** The asked order value; `amount` and `xuAmount` are what was applied (may be lower, or 0). */
  requestedAmount: number;
  amount: number;
  xuAmount: number;
  reason: string;
  providerStatus: ProviderRefundStatus;
}

export interface ViewPaymentTransaction {
  id: string;
  orderId: string;
  buyerId: string;
  amount: number;
  currency: string;
  method: PaymentMethod;
  methodText: string;
  status: PaymentStatus;
  statusText: string;
  providerReference: string;
  createdAt: string;
  refundedAmount: number;
  xuAmount: number;
  refundedXu: number;
  refunds: ViewPaymentRefund[];
}

export function getPaymentMethodText(method: PaymentMethod): string {
  switch (method) {
    case PaymentMethod.COD:
      return "Thanh toán khi nhận hàng (COD)";
    case PaymentMethod.MOCK_MOMO:
      return "Ví điện tử (Demo)";
    case PaymentMethod.MOCK_BANK:
      return "Chuyển khoản Ngân hàng (Demo)";
    case PaymentMethod.MOCK_CARD:
      return "Thẻ Tín dụng / Ghi nợ (Demo)";
    case PaymentMethod.NOT_NEEDED:
      return "Không cần thanh toán";
    default:
      return "Chưa xác định";
  }
}

export function getPaymentStatusText(status: PaymentStatus): string {
  switch (status) {
    case PaymentStatus.PENDING:
      return "Chờ thanh toán";
    case PaymentStatus.PAID:
      return "Đã thanh toán";
    case PaymentStatus.FAILED:
      return "Thanh toán thất bại";
    case PaymentStatus.PARTIALLY_REFUNDED:
      return "Đã chấp nhận hoàn một phần";
    case PaymentStatus.REFUNDED:
      return "Đã chấp nhận hoàn toàn bộ";
    case PaymentStatus.CANCELLED:
      return "Đã hủy";
    default:
      return "Chưa xác định";
  }
}

export function refundTransferText(status: ProviderRefundStatus): string {
  switch (status) {
    case ProviderRefundStatus.REQUESTED:
    case ProviderRefundStatus.SENT:
    case ProviderRefundStatus.FAILED:
      return "Đang chuyển tiền về";
    case ProviderRefundStatus.SUCCEEDED:
      return "Đã chuyển tiền về";
    default:
      return "";
  }
}

function mapRefund(r: PaymentRefund): ViewPaymentRefund {
  return {
    id: r.id,
    source: r.source,
    sourceId: r.sourceId,
    requestedAmount: Number(r.requestedAmount),
    amount: Number(r.amount),
    xuAmount: Number(r.xuAmount) || 0,
    reason: r.reason,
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
    methodText: getPaymentMethodText(t.method),
    status: t.status,
    statusText: getPaymentStatusText(t.status),
    providerReference: t.providerReference,
    createdAt,
    refundedAmount: Number(t.refundedAmount),
    xuAmount: Number(t.xuAmount) || 0,
    refundedXu: Number(t.refundedXu) || 0,
    refunds: t.refunds.map(mapRefund),
  };
}
