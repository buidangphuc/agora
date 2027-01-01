import { Code, ConnectError } from "@connectrpc/connect";

import { GENERIC_ERROR_MESSAGE } from "./action-result";
import { errorReason } from "./errors";

export function orderErrorReason(err: unknown): string {
  return errorReason(err, "order");
}

export function orderErrorMessage(
  err: unknown,
  refusals: ReadonlyMap<string, string>,
): string {
  return refusals.get(orderErrorReason(err)) ?? GENERIC_ERROR_MESSAGE;
}

const NEVER_ARRIVED: ReadonlySet<Code> = new Set([
  Code.InvalidArgument,
  Code.FailedPrecondition,
  Code.AlreadyExists,
  Code.PermissionDenied,
  Code.Unauthenticated,
  Code.NotFound,
  Code.ResourceExhausted,
  Code.OutOfRange,
  Code.Unimplemented,
]);

export function mayHaveArrived(err: unknown): boolean {
  return !NEVER_ARRIVED.has(ConnectError.from(err).code);
}
