import { Code, ConnectError } from "@connectrpc/connect";
import { describe, expect, it } from "vitest";

import {
  ApiError,
  ErrorInfo,
  codeOf,
  errorReason,
  errorReasons,
  toApiError,
} from "./errors";
import { orderErrorMessage, orderErrorReason } from "./order-errors";

describe("toApiError", () => {
  const cases: [Code, string][] = [
    [Code.Unauthenticated, "unauthenticated"],
    [Code.PermissionDenied, "forbidden"],
    [Code.NotFound, "not_found"],
    [Code.InvalidArgument, "invalid"],
    [Code.FailedPrecondition, "invalid"],
    [Code.OutOfRange, "invalid"],
    [Code.AlreadyExists, "invalid"],
    [Code.Unavailable, "unavailable"],
    [Code.DeadlineExceeded, "unavailable"],
    [Code.ResourceExhausted, "unavailable"],
    [Code.Internal, "internal"],
    [Code.Unknown, "internal"],
  ];
  it.each(cases)("maps Connect code %s to %s", (code, kind) => {
    const err = toApiError(new ConnectError("boom", code), "req-1");
    expect(err).toBeInstanceOf(ApiError);
    expect(err.kind).toBe(kind);
    expect(err.code).toBe(code);
    expect(err.message).toBe("boom");
    expect(err.requestId).toBe("req-1");
  });

  it("maps a non-Connect error to internal", () => {
    expect(toApiError(new TypeError("x")).kind).toBe("internal");
    expect(toApiError("nope").kind).toBe("internal");
  });

  it("returns an ApiError unchanged", () => {
    const e = new ApiError("not_found", "gone");
    expect(toApiError(e)).toBe(e);
  });
});

describe("error reasons", () => {
  const refused = (...details: { reason: string; domain: string }[]) =>
    new ConnectError(
      "refused",
      Code.FailedPrecondition,
      undefined,
      details.map((d) => new ErrorInfo(d)),
    );

  it("reads the first reason, or the first one of a domain", () => {
    const err = refused(
      { reason: "UPSTREAM", domain: "team-payment" },
      { reason: "OUT_OF_STOCK", domain: "team-order" },
    );
    expect(errorReason(err)).toBe("UPSTREAM");
    expect(errorReason(err, "team-order")).toBe("OUT_OF_STOCK");
    expect(errorReasons(err)).toEqual(["UPSTREAM", "OUT_OF_STOCK"]);
    expect(orderErrorReason(err)).toBe("OUT_OF_STOCK");
  });

  it("is empty without a detail and for other errors", () => {
    expect(errorReason(refused())).toBe("");
    expect(errorReason(new Error("x"))).toBe("");
    expect(codeOf(new Error("x"))).toBeUndefined();
    expect(codeOf(refused())).toBe(Code.FailedPrecondition);
  });

  it("maps an order refusal to its message and anything else to the generic one", () => {
    const refusals = new Map([["OUT_OF_STOCK", "Hết hàng"]]);
    const known = refused({ reason: "OUT_OF_STOCK", domain: "team-order" });
    expect(orderErrorMessage(known, refusals)).toBe("Hết hàng");
    expect(orderErrorMessage(new Error("db down"), refusals)).toMatch(
      /^Có lỗi xảy ra/,
    );
  });
});
