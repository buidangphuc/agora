import { Timestamp } from "@bufbuild/protobuf";
import { Code, ConnectError, createRouterTransport } from "@connectrpc/connect";
import { XuService } from "@fe-platform/contract/platform/promotion/v1/xu_connect";
import {
  CheckInResponse,
  GetMyXuResponse,
  type ListMyXuEntriesRequest,
  ListMyXuEntriesResponse,
  XuEntryKind,
} from "@fe-platform/contract/platform/promotion/v1/xu_pb";
import { beforeEach, describe, expect, it, vi } from "vitest";

const wire = vi.hoisted(() => ({ transport: {} as unknown }));

vi.mock("@connectrpc/connect-node", () => ({
  createConnectTransport: () => wire.transport,
}));
vi.mock("./session.js", () => ({ getToken: () => "test-token" }));

import { checkIn, getMyXu, listMyXuEntries } from "./xu.js";

const at = (iso: string) => Timestamp.fromDate(new Date(iso));
const listed: ListMyXuEntriesRequest[] = [];

beforeEach(() => {
  listed.length = 0;
  wire.transport = createRouterTransport(({ service }) => {
    service(XuService, {
      checkIn: () =>
        new CheckInResponse({ streak: 3, earnedXu: 200n, balanceXu: 10600n }),
      getMyXu: () =>
        new GetMyXuResponse({
          balanceXu: 10200n,
          streak: 2,
          nextExpiryAt: at("2027-12-25T16:59:59Z"),
          nextExpiryXu: 200n,
        }),
      listMyXuEntries: (req) => {
        listed.push(req);
        return new ListMyXuEntriesResponse({
          entries: [
            {
              id: "e1",
              kind: XuEntryKind.EXPIRE,
              amountXu: -200n,
              createdAt: at("2026-12-25T03:00:00Z"),
            },
          ],
          page: { nextCursor: "next" },
        });
      },
    });
  });
});

describe("xu gateway module", () => {
  it("maps balance, streak and the Vietnam date of the next expiry", async () => {
    await expect(getMyXu()).resolves.toEqual({
      balance: 10200,
      streak: 2,
      nextExpiryXu: 200,
      nextExpiryDate: "25/12/2027",
    });
  });

  it("maps a check-in", async () => {
    await expect(checkIn()).resolves.toEqual({
      streak: 3,
      earned: 200,
      balance: 10600,
    });
  });

  it("asks for one page of entries and maps them", async () => {
    const page = await listMyXuEntries("c1");
    expect(listed[0].page?.cursor).toBe("c1");
    expect(page.nextCursor).toBe("next");
    expect(page.entries).toEqual([
      expect.objectContaining({ id: "e1", kind: "EXPIRE", amount: -200 }),
    ]);
  });

  it("does not turn a failure into a zero", async () => {
    wire.transport = createRouterTransport(({ service }) => {
      service(XuService, {
        getMyXu: () => {
          throw new ConnectError("down", Code.Unavailable);
        },
      });
    });
    await expect(getMyXu()).rejects.toThrow();
  });
});
