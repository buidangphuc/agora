import { errorMetadata, errorReason } from "@fe-platform/contract/errors";
import { orderErrorReason } from "@fe-platform/contract/order-errors";
import { errorText, refusalText } from "@fe-platform/contract/views/refusals";

export function flashLimitRefusal(err: unknown): string | undefined {
  return orderErrorReason(err) === "FLASH_BUYER_LIMIT"
    ? errorText(err, "buyer")
    : undefined;
}

const GONE_VARIANT = new Set(["VARIANT_REQUIRED", "VARIANT_UNKNOWN"]);

export function goneLine(err: unknown): string | undefined {
  return GONE_VARIANT.has(orderErrorReason(err))
    ? errorMetadata(err, "order").cart_item_id
    : undefined;
}

export function buyerOrderError(err: unknown): string {
  return errorText(err, "buyer");
}

export function buyerPaymentRefusal(err: unknown): string | undefined {
  return errorReason(err, "payment") ? refusalText(err, "buyer") : undefined;
}
