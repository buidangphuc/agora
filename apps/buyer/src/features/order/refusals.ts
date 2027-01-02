import { errorReason } from "@fe-platform/contract/errors";
import { orderErrorReason } from "@fe-platform/contract/order-errors";
import { errorText, refusalText } from "@fe-platform/contract/views/refusals";

export function flashLimitRefusal(err: unknown): string | undefined {
  return orderErrorReason(err) === "FLASH_BUYER_LIMIT"
    ? errorText(err, "buyer")
    : undefined;
}

export function buyerOrderError(err: unknown): string {
  return errorText(err, "buyer");
}

export function buyerPaymentRefusal(err: unknown): string | undefined {
  return errorReason(err, "payment") ? refusalText(err, "buyer") : undefined;
}
