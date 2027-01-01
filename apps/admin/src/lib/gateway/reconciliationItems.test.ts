import { Timestamp } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { ReconciliationRule } from "@fe-platform/contract/platform/payment/v1/payment_pb";

import { makeClients } from "./client";
import { listOpenItems } from "./reconciliationItems";

vi.mock("./client", () => ({ makeClients: vi.fn() }));
vi.mock("./session", () => ({ getToken: () => "t" }));

const call = vi.fn();

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(makeClients).mockReturnValue({
    payment: { listReconciliationItems: call },
  } as never);
});

const fails = (code: Code) => new ConnectError("raw upstream", code);

describe("listOpenItems", () => {
  it("asks by seller and order and maps the items", async () => {
    const item = { rule: ReconciliationRule.ORDER_ZERO, subjectId: "o1" };
    call.mockResolvedValue({
      items: [
        {
          item,
          sellerId: "s1",
          orderId: "o1",
          proposedAmount: -12n,
          bookingMissing: true,
          compareAgain: true,
          accountErased: true,
          otherItemFirst: true,
          firstSeen: Timestamp.fromDate(new Date("2026-12-01T00:00:00Z")),
        },
        { sellerId: "" },
      ],
      page: { nextCursor: "n" },
    });
    expect(await listOpenItems({ sellerId: "s1", orderId: "o1" }, "c")).toEqual(
      {
        status: "ok",
        nextCursor: "n",
        rows: [
          {
            item,
            sellerId: "s1",
            orderId: "o1",
            proposedAmount: -12,
            bookingMissing: true,
            compareAgain: true,
            accountErased: true,
            otherItemFirst: true,
            firstSeen: "2026-12-01T00:00:00.000Z",
          },
        ],
      },
    );
    expect(call).toHaveBeenCalledWith(
      {
        sellerId: "s1",
        orderId: "o1",
        page: { cursor: "c", pageSize: 20 },
      },
      { timeoutMs: 5000 },
    );
  });

  it("asks for a larger page when told to", async () => {
    call.mockResolvedValue({ items: [] });
    await listOpenItems({}, "", 100);
    expect(call.mock.calls[0][0]).toEqual({
      sellerId: "",
      orderId: "",
      page: { cursor: "", pageSize: 100 },
    });
  });

  it.each([
    [Code.Unauthenticated, "unauthenticated"],
    [Code.PermissionDenied, "forbidden"],
    [Code.Internal, "unavailable"],
  ])("maps a failed read %s", async (code, status) => {
    call.mockRejectedValue(fails(code));
    expect(await listOpenItems({}, "")).toEqual({ status });
  });
});
