import { Timestamp } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { SellerDebtCause } from "@fe-platform/contract/platform/payment/v1/payment_pb";

import { makeClients } from "./client";
import { listSellerDebts } from "./debts";

vi.mock("./client", () => ({ makeClients: vi.fn() }));
vi.mock("./session", () => ({ getToken: () => "t" }));

const call = vi.fn();

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(makeClients).mockReturnValue({
    payment: { listSellerDebts: call },
  } as never);
});

const fails = (code: Code) => new ConnectError("raw upstream", code);

describe("listSellerDebts", () => {
  it("asks for 20 and maps the debts", async () => {
    call.mockResolvedValue({
      debts: [
        {
          id: "d1",
          sellerId: "s1",
          amount: 70n,
          peakAmount: 90n,
          cause: SellerDebtCause.REFUND,
          orderId: "o1",
          openedAt: Timestamp.fromDate(new Date("2026-12-01T00:00:00Z")),
          openPayouts: 30n,
        },
      ],
      page: { nextCursor: "n" },
    });
    expect(await listSellerDebts("c")).toEqual({
      status: "ok",
      nextCursor: "n",
      rows: [
        {
          id: "d1",
          sellerId: "s1",
          amount: 70,
          peak: 90,
          cause: SellerDebtCause.REFUND,
          orderId: "o1",
          openedAt: "2026-12-01T00:00:00.000Z",
          openPayouts: 30,
        },
      ],
    });
    expect(call).toHaveBeenCalledWith(
      { page: { cursor: "c", pageSize: 20 } },
      { timeoutMs: 5000 },
    );
  });

  it.each([
    [Code.Unauthenticated, "unauthenticated"],
    [Code.PermissionDenied, "forbidden"],
    [Code.Internal, "unavailable"],
  ])("maps a failed read %s", async (code, status) => {
    call.mockRejectedValue(fails(code));
    expect(await listSellerDebts("")).toEqual({ status });
  });
});
