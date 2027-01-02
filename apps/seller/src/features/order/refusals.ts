import {
  mayHaveArrived,
  orderErrorReason,
} from "@fe-platform/contract/order-errors";
import { errorText, refusalText } from "@fe-platform/contract/views/refusals";

import { NO_ANSWER } from "@/lib/action-result";

export function sellerOrderError(err: unknown): string {
  return errorText(err, "seller");
}

export function sellerMoveError(err: unknown): string {
  return refusalText(err, "seller") === undefined && mayHaveArrived(err)
    ? NO_ANSWER
    : sellerOrderError(err);
}

export function sellerShipRefusal(err: unknown): string | undefined {
  return orderErrorReason(err) === "ORDER_STATUS_NOT_ALLOWED"
    ? undefined
    : refusalText(err, "seller");
}
