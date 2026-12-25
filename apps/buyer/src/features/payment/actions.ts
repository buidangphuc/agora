"use server";

import { revalidatePath } from "next/cache";

import { buyerPaymentRefusal } from "@/features/order/refusals";
import { GENERIC_ERROR_MESSAGE, fail } from "@/lib/action-result";
import {
  completeMockPayment,
  getPaymentAttempt,
  startPayment,
} from "@/lib/gateway/payment";
import { MockPaymentOutcome } from "@fe-platform/contract/platform/payment/v1/payment_pb";

import {
  type AttemptOutcome,
  attemptOutcome,
  isPaymentPage,
} from "./domain/attemptOutcome";

export type StartPaymentResult =
  | { ok: true; next: string }
  | { ok: true; paid: true }
  | { ok: false; error: string; refused?: boolean };

const returnPage = (attemptId: string) =>
  `/checkout/pay/return?attempt=${encodeURIComponent(attemptId)}`;

export async function startPaymentAction(
  orderIds: string[],
): Promise<StartPaymentResult> {
  try {
    const { attempt, redirectUrl } = await startPayment(orderIds);
    if (!attempt) {
      revalidatePath("/account/orders");
      return { ok: true, paid: true };
    }
    if (attempt.confirming) return { ok: true, next: returnPage(attempt.id) };
    if (!isPaymentPage(redirectUrl)) return fail(GENERIC_ERROR_MESSAGE);
    return { ok: true, next: redirectUrl };
  } catch (err: unknown) {
    const refusal = buyerPaymentRefusal(err);
    return refusal
      ? { ok: false, error: refusal, refused: true }
      : fail(GENERIC_ERROR_MESSAGE);
  }
}

export async function completeMockPaymentAction(
  attemptId: string,
  success: boolean,
): Promise<{ ok: true; next: string } | { ok: false; error: string }> {
  try {
    await completeMockPayment(
      attemptId,
      success ? MockPaymentOutcome.SUCCESS : MockPaymentOutcome.FAILURE,
    );
    revalidatePath("/account/orders");
    return { ok: true, next: returnPage(attemptId) };
  } catch {
    return fail(GENERIC_ERROR_MESSAGE);
  }
}

export async function readAttemptAction(
  attemptId: string,
): Promise<AttemptOutcome> {
  try {
    const attempt = await getPaymentAttempt(attemptId);
    return attempt ? attemptOutcome(attempt) : "waiting";
  } catch {
    return "waiting";
  }
}
