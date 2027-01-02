import { Code, ConnectError } from "@connectrpc/connect";

import { errorReason } from "./errors";

export function orderErrorReason(err: unknown): string {
  return errorReason(err, "order");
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
