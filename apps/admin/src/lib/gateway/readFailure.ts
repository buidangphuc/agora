import { Code, ConnectError } from "@connectrpc/connect";

export type ReadFailureResult = {
  status: "unauthenticated" | "forbidden" | "unavailable";
};

export function readFailure(err: unknown): ReadFailureResult {
  const code = err instanceof ConnectError ? err.code : undefined;
  if (code === Code.Unauthenticated) return { status: "unauthenticated" };
  if (code === Code.PermissionDenied) return { status: "forbidden" };
  return { status: "unavailable" };
}
