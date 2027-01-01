import "server-only";

import { Code, ConnectError } from "@connectrpc/connect";
import {
  type PaymentMethod,
  type PaymentRefundSource,
  PaymentStatus,
  type ProviderRefundStatus,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { mapTransaction } from "@fe-platform/contract/views/payment";

import { makeClients } from "./client.js";
import { getToken } from "./session.js";

const TIMEOUT_MS = 5000;

export interface PaymentRefundRow {
  id: string;
  source: PaymentRefundSource;
  amount: number;
  xuAmount: number;
  createdAt: string;
  providerStatus: ProviderRefundStatus;
}

export interface PaymentDetail {
  id: string;
  orderId: string;
  buyerId: string;
  method: PaymentMethod;
  status: PaymentStatus;
  refundable: boolean;
  amount: number;
  xuAmount: number;
  refundedAmount: number;
  refundedXu: number;
  /** What is left to refund: money and xu together. */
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
  compensation: number;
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
        method: t.method,
        status: t.status,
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
          source: r.source,
          amount: Number(r.amount),
          xuAmount: Number(r.xuAmount),
          createdAt: r.createdAt?.toDate().toISOString() ?? "",
          providerStatus: r.providerStatus,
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
        compensation: Number(res.compensation),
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
