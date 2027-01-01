import { Code, ConnectError } from "@connectrpc/connect";
import { describe, expect, it } from "vitest";

import { ErrorInfo } from "./errors";
import { mayHaveArrived } from "./order-errors";

describe("mayHaveArrived", () => {
  const refusedBeforeAnyWrite = [
    Code.InvalidArgument,
    Code.FailedPrecondition,
    Code.AlreadyExists,
    Code.PermissionDenied,
    Code.Unauthenticated,
    Code.NotFound,
    Code.ResourceExhausted,
    Code.OutOfRange,
    Code.Unimplemented,
  ];
  const cases = Object.values(Code)
    .filter((code): code is Code => typeof code === "number")
    .map(
      (code) =>
        [Code[code], code, !refusedBeforeAnyWrite.includes(code)] as const,
    );

  it.each(cases)("answers for %s", (_name, code, expected) => {
    expect(mayHaveArrived(new ConnectError("boom", code))).toBe(expected);
  });

  it("decides by the code, also when the error carries a reason", () => {
    const err = new ConnectError("boom", Code.Unavailable, undefined, [
      new ErrorInfo({ reason: "REFUND_AMOUNT_INVALID", domain: "order" }),
    ]);
    expect(mayHaveArrived(err)).toBe(true);
  });

  it("may have arrived when a plain error was thrown", () => {
    expect(mayHaveArrived(new Error("socket hang up"))).toBe(true);
  });
});
