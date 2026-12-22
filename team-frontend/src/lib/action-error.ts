import { proto3 } from "@bufbuild/protobuf";
import { ConnectError } from "@connectrpc/connect";

import { GENERIC_ERROR_MESSAGE } from "@/lib/action-result";

export const ErrorInfo = proto3.makeMessageType("google.rpc.ErrorInfo", [
  { no: 1, name: "reason", kind: "scalar", T: 9 },
  { no: 2, name: "domain", kind: "scalar", T: 9 },
]);

export function orderErrorReason(err: unknown): string {
  if (!(err instanceof ConnectError)) return "";
  const info = err
    .findDetails(ErrorInfo)
    .find((d) => d.domain === "team-order");
  return info?.reason ?? "";
}

export function orderErrorMessage(
  err: unknown,
  refusals: ReadonlyMap<string, string>,
): string {
  return refusals.get(orderErrorReason(err)) ?? GENERIC_ERROR_MESSAGE;
}
