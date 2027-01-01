import { Code, ConnectError } from "@connectrpc/connect";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { quoteUndo } from "@/lib/gateway/undos";
import { ErrorInfo } from "@fe-platform/contract/errors";

import { quoteUndoAction } from "./undoActions";

vi.mock("@/lib/gateway/undos", () => ({ quoteUndo: vi.fn() }));

const ASK = { orderId: "o1", ask: "cancel" } as const;

const refusal = (reason: string, code: Code) =>
  new ConnectError("raw", code, undefined, [
    new ErrorInfo({ reason, domain: "order" }),
  ]);

beforeEach(() => vi.clearAllMocks());

describe("quoteUndoAction", () => {
  it("answers the quote", async () => {
    vi.mocked(quoteUndo).mockResolvedValue({ asked: 1 } as never);
    expect(await quoteUndoAction(ASK)).toEqual({
      status: "ok",
      quote: { asked: 1 },
    });
    expect(quoteUndo).toHaveBeenCalledWith(ASK);
  });

  it.each([
    ["REFUND_AMOUNT_INVALID", Code.InvalidArgument],
    ["ORDER_STATUS_NOT_ALLOWED", Code.FailedPrecondition],
  ])("names the reason of a refusal: %s", async (reason, code) => {
    vi.mocked(quoteUndo).mockRejectedValue(refusal(reason, code));
    const res = await quoteUndoAction(ASK);
    expect(res.status).toBe("refused");
    expect(res.status === "refused" && res.error).not.toContain("raw");
  });

  it.each([
    new ConnectError("raw", Code.Unavailable),
    new ConnectError("raw", Code.FailedPrecondition),
    new Error("boom"),
  ])("claims nothing when it fails: %s", async (error) => {
    vi.mocked(quoteUndo).mockRejectedValue(error);
    expect(await quoteUndoAction(ASK)).toEqual({ status: "unavailable" });
  });
});
