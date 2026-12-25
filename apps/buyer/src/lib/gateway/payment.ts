import "server-only";

import { Code, ConnectError } from "@connectrpc/connect";
import {
  type ViewPaymentTransaction,
  getPaymentMethodText,
  mapTransaction,
} from "@fe-platform/contract/views/payment";
export {
  type ViewPaymentRefund,
  type ViewPaymentTransaction,
  getPaymentMethodText,
  getPaymentStatusText,
  refundTransferText,
} from "@fe-platform/contract/views/payment";

import type {
  MockPaymentOutcome,
  PaymentAttempt,
  PaymentAttemptStatus,
  PaymentMethod,
  PaymentStatus,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { makeClients } from "./client.js";
import { getToken } from "./session.js";

function gateway() {
  return makeClients(getToken());
}

/** The methods the payment service can serve now; null when they cannot be read. */
export async function listPaymentMethods(): Promise<PaymentMethod[] | null> {
  try {
    return (await gateway().payment.listPaymentMethods({})).methods;
  } catch {
    return null;
  }
}

export async function getPayment(
  id?: string,
  orderId?: string,
): Promise<ViewPaymentTransaction | null> {
  try {
    const res = await gateway().payment.getPayment({
      id: id ?? "",
      orderId: orderId ?? "",
    });
    return res.transaction ? mapTransaction(res.transaction) : null;
  } catch {
    return null;
  }
}

export interface ViewAttemptItem {
  orderId: string;
  amount: number;
  status: PaymentStatus;
}

export interface ViewPaymentAttempt {
  id: string;
  status: PaymentAttemptStatus;
  methodText: string;
  amount: number;
  confirming: boolean;
  items: ViewAttemptItem[];
}

function mapAttempt(a: PaymentAttempt): ViewPaymentAttempt {
  return {
    id: a.id,
    status: a.status,
    methodText: getPaymentMethodText(a.method),
    amount: Number(a.amount),
    confirming: a.confirming,
    items: a.items.map((it) => ({
      orderId: it.orderId,
      amount: Number(it.amount),
      status: it.status,
    })),
  };
}

export async function startPayment(orderIds: string[]): Promise<{
  attempt: ViewPaymentAttempt | null;
  redirectUrl: string;
}> {
  const res = await gateway().payment.startPayment({ orderIds });
  return {
    attempt: res.attempt ? mapAttempt(res.attempt) : null,
    redirectUrl: res.redirectUrl,
  };
}

const HIDDEN_ATTEMPT = new Set([
  Code.NotFound,
  Code.PermissionDenied,
  Code.InvalidArgument,
]);

export async function getPaymentAttempt(
  attemptId: string,
): Promise<ViewPaymentAttempt | null> {
  try {
    const res = await gateway().payment.getPaymentAttempt({ attemptId });
    return res.attempt ? mapAttempt(res.attempt) : null;
  } catch (err: unknown) {
    if (err instanceof ConnectError && HIDDEN_ATTEMPT.has(err.code)) {
      return null;
    }
    throw err;
  }
}

export async function completeMockPayment(
  attemptId: string,
  outcome: MockPaymentOutcome,
): Promise<void> {
  await gateway().payment.completeMockPayment({ attemptId, outcome });
}
