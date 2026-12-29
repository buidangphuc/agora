import "server-only";

import { Code, ConnectError } from "@connectrpc/connect";
import {
  PaymentRefundSource,
  PaymentStatus,
  ProviderRefundStatus,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { mapTransaction } from "@fe-platform/contract/views/payment";

import { refundStatusText } from "@/features/admin/domain/refundParams";

import { makeClients } from "./client.js";
import { getToken } from "./session.js";

const TIMEOUT_MS = 5000;
const REFUND_TIMEOUT_MS = 10_000;

export interface PaymentRefundRow {
  id: string;
  sourceText: string;
  amount: number;
  xuAmount: number;
  reason: string;
  createdAt: string;
  providerText: string;
}

export interface PaymentDetail {
  id: string;
  orderId: string;
  buyerId: string;
  methodText: string;
  statusText: string;
  refundable: boolean;
  amount: number;
  xuAmount: number;
  refundedAmount: number;
  refundedXu: number;
  /** What RefundPayment still takes: money and xu together. */
  remainder: number;
  refunds: PaymentRefundRow[];
}

export interface SettlementView {
  credited: number;
  commission: number;
  commissionReversed: number;
  refundDeducted: number;
  platformVoucherClawback: number;
  xuCredited: number;
  xuClawback: number;
  net: number;
  commissionRatePercent: number;
}

export type PaymentLookupField = "order" | "payment";

export type GetPaymentResult =
  | { status: "ok"; payment: PaymentDetail }
  | {
      status: "not_found" | "unauthenticated" | "forbidden" | "unavailable";
    };

export type GetSettlementResult =
  | { status: "ok"; settlement: SettlementView }
  | { status: "not_settled" | "unavailable" };

export type RefundPaymentStatus =
  | "ok"
  | "refused"
  | "conflict"
  | "invalid"
  | "not_found"
  | "unauthenticated"
  | "forbidden"
  | "unavailable"
  | "unknown";

const SOURCES: Record<PaymentRefundSource, string> = {
  [PaymentRefundSource.UNSPECIFIED]: "Chưa xác định",
  [PaymentRefundSource.SELLER_OR_ADMIN]: "Người bán hoặc nhân viên",
  [PaymentRefundSource.RETURN]: "Trả hàng",
  [PaymentRefundSource.ORDER_CANCEL]: "Hủy đơn",
  [PaymentRefundSource.LEGACY]: "Dữ liệu cũ",
};

const codeOf = (err: unknown) =>
  err instanceof ConnectError ? err.code : undefined;

export async function getPayment(
  field: PaymentLookupField,
  id: string,
): Promise<GetPaymentResult> {
  try {
    const res = await makeClients(getToken()).payment.getPayment(
      field === "order" ? { orderId: id } : { id },
      { timeoutMs: TIMEOUT_MS },
    );
    if (!res.transaction) return { status: "not_found" };
    const t = mapTransaction(res.transaction);
    return {
      status: "ok",
      payment: {
        id: t.id,
        orderId: t.orderId,
        buyerId: t.buyerId,
        methodText: t.methodText,
        statusText: t.statusText,
        refundable:
          t.status === PaymentStatus.PAID ||
          t.status === PaymentStatus.PARTIALLY_REFUNDED,
        amount: t.amount,
        xuAmount: t.xuAmount,
        refundedAmount: t.refundedAmount,
        refundedXu: t.refundedXu,
        remainder: Math.max(
          0,
          t.amount + t.xuAmount - t.refundedAmount - t.refundedXu,
        ),
        refunds: res.transaction.refunds.map((r) => ({
          id: r.id,
          sourceText: SOURCES[r.source] ?? "Chưa xác định",
          amount: Number(r.amount),
          xuAmount: Number(r.xuAmount),
          reason: r.reason,
          createdAt: r.createdAt?.toDate().toISOString() ?? "",
          providerText:
            r.providerStatus === ProviderRefundStatus.UNSPECIFIED
              ? "—"
              : refundStatusText(r.providerStatus, false),
        })),
      },
    };
  } catch (err) {
    switch (codeOf(err)) {
      case Code.NotFound:
      case Code.InvalidArgument:
        return { status: "not_found" };
      case Code.Unauthenticated:
        return { status: "unauthenticated" };
      case Code.PermissionDenied:
        return { status: "forbidden" };
      default:
        return { status: "unavailable" };
    }
  }
}

export async function getSettlement(
  orderId: string,
): Promise<GetSettlementResult> {
  try {
    const res = await makeClients(getToken()).payment.getOrderSettlement(
      { orderId },
      { timeoutMs: TIMEOUT_MS },
    );
    return {
      status: "ok",
      settlement: {
        credited: Number(res.credited),
        commission: Number(res.commission),
        commissionReversed: Number(res.commissionReversed),
        refundDeducted: Number(res.refundDeducted),
        platformVoucherClawback: Number(res.platformVoucherClawback),
        xuCredited: Number(res.xuCredited),
        xuClawback: Number(res.xuClawback),
        net: Number(res.net),
        commissionRatePercent: res.commissionRateBps / 100,
      },
    };
  } catch (err) {
    return {
      status: codeOf(err) === Code.NotFound ? "not_settled" : "unavailable",
    };
  }
}

export async function refundPayment(
  paymentId: string,
  refundId: string,
  amount: number,
  reason: string,
): Promise<RefundPaymentStatus> {
  try {
    await makeClients(getToken()).payment.refundPayment(
      { paymentId, refundId, amount: BigInt(amount), reason },
      { timeoutMs: REFUND_TIMEOUT_MS },
    );
    return "ok";
  } catch (err) {
    switch (codeOf(err)) {
      case Code.FailedPrecondition:
        return "refused";
      case Code.AlreadyExists:
        return "conflict";
      case Code.InvalidArgument:
        return "invalid";
      case Code.NotFound:
        return "not_found";
      case Code.Unauthenticated:
        return "unauthenticated";
      case Code.PermissionDenied:
        return "forbidden";
      case Code.Unavailable:
        return "unavailable";
      default:
        return "unknown";
    }
  }
}
