import "server-only";

import {
  type ViewPaymentTransaction,
  mapTransaction,
} from "@fe-platform/contract/views/payment";
export {
  type ViewPaymentRefund,
  type ViewPaymentTransaction,
  getPaymentMethodText,
  getPaymentStatusText,
} from "@fe-platform/contract/views/payment";

import { PaymentMethod } from "@fe-platform/contract/platform/payment/v1/payment_pb";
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

export async function createPayment(
  orderId: string,
  method: PaymentMethod,
): Promise<{ transaction: ViewPaymentTransaction; paymentUrl: string }> {
  const res = await gateway().payment.createPayment({
    orderId,
    method,
  });
  if (!res.transaction) throw new Error("create payment failed");
  return {
    transaction: mapTransaction(res.transaction),
    paymentUrl: res.paymentUrl,
  };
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

export async function processMockPayment(
  transactionId: string,
  simulateSuccess: boolean,
): Promise<{
  transaction: ViewPaymentTransaction;
  success: boolean;
  message: string;
}> {
  const res = await gateway().payment.processMockPayment({
    transactionId,
    simulateSuccess,
  });
  if (!res.transaction) throw new Error("process mock payment failed");
  return {
    transaction: mapTransaction(res.transaction),
    success: res.success,
    message: res.message,
  };
}
