import { GENERIC_ERROR_MESSAGE } from "./action-result";
import { errorReason } from "./errors";

export function orderErrorReason(err: unknown): string {
  return errorReason(err, "team-order");
}

export function orderErrorMessage(
  err: unknown,
  refusals: ReadonlyMap<string, string>,
): string {
  return refusals.get(orderErrorReason(err)) ?? GENERIC_ERROR_MESSAGE;
}
