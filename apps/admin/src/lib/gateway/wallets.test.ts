import { Timestamp } from "@bufbuild/protobuf";
import { beforeEach, describe, expect, it, vi } from "vitest";

import {
  SellerDebtCause,
  WalletEntryStatus,
  WalletTransactionType,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";

import { makeClients } from "./client";
import { getSellerBalance, listSellerLedger } from "./wallets";

vi.mock("./client", () => ({ makeClients: vi.fn() }));
vi.mock("./session", () => ({ getToken: () => "t" }));

const call = vi.fn();

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(makeClients).mockReturnValue({
    payment: { getWalletBalance: call, listLedgerEntries: call },
  } as never);
});

describe("the wallet calls of the admin app", () => {
  it("reads the debt of a balance below 0", async () => {
    call.mockResolvedValue({
      balance: -5n,
      withdrawable: 0n,
      held: 2n,
      heldForRulings: 1n,
      debt: {
        cause: SellerDebtCause.CORRECTION,
        orderId: "o1",
        openedAt: Timestamp.fromDate(new Date("2026-12-01T00:00:00Z")),
      },
    });
    expect(await getSellerBalance("s1")).toEqual({
      status: "ok",
      balance: -5,
      withdrawable: 0,
      held: 2,
      heldForRulings: 1,
      debt: {
        cause: SellerDebtCause.CORRECTION,
        orderId: "o1",
        openedAt: "2026-12-01T00:00:00.000Z",
      },
    });
  });

  it("has no debt without one in the answer", async () => {
    call.mockResolvedValue({
      balance: 5n,
      withdrawable: 5n,
      held: 0n,
      heldForRulings: 0n,
    });
    expect(await getSellerBalance("s1")).toMatchObject({ debt: null });
  });

  it("maps the batch, the order and the batch amount of a line", async () => {
    call.mockResolvedValue({
      entries: [
        {
          id: "e1",
          entryType: WalletTransactionType.COMMISSION,
          entryStatus: WalletEntryStatus.UNSPECIFIED,
          amount: -10n,
          referenceId: "r1",
          batchId: "sale:o1",
          orderId: "o1",
          batchAmount: 90n,
        },
      ],
    });
    expect(await listSellerLedger("s1", "")).toEqual({
      status: "ok",
      nextCursor: "",
      rows: [
        {
          id: "e1",
          type: WalletTransactionType.COMMISSION,
          status: WalletEntryStatus.UNSPECIFIED,
          amount: -10,
          referenceId: "r1",
          createdAt: "",
          batchId: "sale:o1",
          orderId: "o1",
          batchAmount: 90,
        },
      ],
    });
  });
});
