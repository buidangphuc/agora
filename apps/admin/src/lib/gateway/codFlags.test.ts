import { Timestamp } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { read } from "./words";

import { ErrorInfo } from "@fe-platform/contract/errors";
import {
  SellerCodFlagOutcome,
  SellerCodFlagStatus,
} from "@fe-platform/contract/platform/order/v1/order_pb";

import { makeClients } from "./client.js";
import { listCodFlags, resolveCodFlag } from "./codFlags.js";

vi.mock("./client.js", () => ({ makeClients: vi.fn() }));
vi.mock("./session.js", () => ({ getToken: vi.fn(() => "test-token") }));

function stub(order: Record<string, ReturnType<typeof vi.fn>>) {
  vi.mocked(makeClients).mockReturnValue({ order } as never);
  return order;
}

const at = (iso: string) => Timestamp.fromDate(new Date(iso));

beforeEach(() => vi.clearAllMocks());

describe("listCodFlags", () => {
  it("asks for one status and maps the flags in the given order", async () => {
    const order = stub({
      listSellerCodFlags: vi.fn().mockResolvedValue({
        flags: [
          {
            id: "f1",
            sellerId: "s1",
            settledCount: 5,
            deliveredCount: 24,
            windowStart: at("2026-11-25T00:00:00Z"),
            status: SellerCodFlagStatus.OPEN,
            outcome: SellerCodFlagOutcome.UNSPECIFIED,
            note: "",
            createdAt: at("2026-12-25T00:00:00Z"),
            settledReturns: [
              {
                returnId: "r1",
                orderId: "o1",
                refundAmount: 120000n,
                settledAt: at("2026-12-24T00:00:00Z"),
              },
            ],
          },
          {
            id: "f2",
            sellerId: "s2",
            settledCount: 6,
            deliveredCount: 6,
            status: SellerCodFlagStatus.RESOLVED,
            outcome: SellerCodFlagOutcome.ACTIONED,
            note: "Đã khóa",
            settledReturns: [],
          },
        ],
        page: { nextCursor: "c1" },
      }),
    });
    const res = await listCodFlags("OPEN", "c0");
    expect(order.listSellerCodFlags).toHaveBeenCalledWith(
      {
        status: SellerCodFlagStatus.OPEN,
        page: { cursor: "c0", pageSize: 20 },
      },
      { timeoutMs: 5000 },
    );
    expect(res).toEqual({
      status: "ok",
      nextCursor: "c1",
      rows: [
        {
          id: "f1",
          sellerId: "s1",
          settled: 5,
          delivered: 24,
          windowStart: "2026-11-25T00:00:00.000Z",
          createdAt: "2026-12-25T00:00:00.000Z",
          outcome: "",
          note: "",
          returns: [
            {
              id: "r1",
              orderId: "o1",
              amount: 120000,
              settledAt: "2026-12-24T00:00:00.000Z",
            },
          ],
        },
        {
          id: "f2",
          sellerId: "s2",
          settled: 6,
          delivered: 6,
          windowStart: "",
          createdAt: "",
          outcome: "ACTIONED",
          note: "Đã khóa",
          returns: [],
        },
      ],
    });
  });

  it.each([
    [Code.Unauthenticated, "unauthenticated"],
    [Code.PermissionDenied, "forbidden"],
    [Code.Unavailable, "unavailable"],
    [Code.InvalidArgument, "unavailable"],
  ])("maps the failure %s to %s", async (code, status) => {
    stub({
      listSellerCodFlags: vi
        .fn()
        .mockRejectedValue(new ConnectError("x", code)),
    });
    expect(await listCodFlags("OPEN", "")).toEqual({ status });
  });
});

describe("resolveCodFlag", () => {
  it("sends the outcome and the note", async () => {
    const order = stub({
      resolveSellerCodFlag: vi.fn().mockResolvedValue({}),
    });
    expect(await resolveCodFlag("f1", "DISMISSED", "Hàng tươi sống")).toBe(
      "ok",
    );
    expect(order.resolveSellerCodFlag).toHaveBeenCalledWith(
      {
        id: "f1",
        outcome: SellerCodFlagOutcome.DISMISSED,
        note: "Hàng tươi sống",
      },
      { timeoutMs: 5000 },
    );
  });

  it.each([
    [Code.FailedPrecondition, "COD_FLAG_NOT_OPEN", "handled"],
    [Code.FailedPrecondition, "NEW", "refused"],
    [Code.InvalidArgument, "", "refused"],
    [Code.NotFound, "", "not_found"],
    [Code.Unauthenticated, "", "unauthenticated"],
    [Code.PermissionDenied, "", "forbidden"],
    [Code.Unavailable, "", "unavailable"],
    [Code.DeadlineExceeded, "", "unknown"],
  ])("maps %s %s to %s", async (code, reason, want) => {
    stub({
      resolveSellerCodFlag: vi
        .fn()
        .mockRejectedValue(
          new ConnectError("raw", code, undefined, [
            new ErrorInfo({ reason, domain: "order" }),
          ]),
        ),
    });
    expect(read(await resolveCodFlag("f1", "ACTIONED", "x")).status).toBe(want);
  });
});
