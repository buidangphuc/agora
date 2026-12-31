import { Code, ConnectError } from "@connectrpc/connect";
import { beforeEach, describe, expect, it, vi } from "vitest";

import {
  GetTrackingResponse,
  ParcelDirection,
  ParcelState,
} from "@fe-platform/contract/platform/logistics/v1/logistics_pb";

import { makeClients } from "./client.js";
import { getTracking } from "./orders.js";

vi.mock("./client.js", () => ({ makeClients: vi.fn() }));
vi.mock("./session.js", () => ({
  getToken: vi.fn(() => "test-token"),
  SESSION_COOKIE: "session",
}));

const rpc = vi.fn();

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(makeClients).mockReturnValue({
    logistics: { getTracking: rpc },
  } as never);
});

const toShop = { code: "BACK", direction: ParcelDirection.TO_SHOP };

describe("getTracking", () => {
  it("tells a missing parcel from an outage", async () => {
    rpc.mockRejectedValueOnce(new ConnectError("none", Code.NotFound));
    await expect(getTracking("o1")).resolves.toEqual({ status: "waiting" });
    rpc.mockRejectedValueOnce(new ConnectError("down", Code.Unavailable));
    await expect(getTracking("o1")).resolves.toEqual({
      status: "unavailable",
    });
    rpc.mockResolvedValueOnce(
      new GetTrackingResponse({ parcels: [toShop] }),
    );
    await expect(getTracking("o1")).resolves.toEqual({ status: "waiting" });
    rpc.mockResolvedValueOnce(
      new GetTrackingResponse({
        parcels: [
          toShop,
          {
            code: "CC1",
            direction: ParcelDirection.TO_BUYER,
            state: ParcelState.IN_TRANSIT,
          },
        ],
      }),
    );
    await expect(getTracking("o1")).resolves.toMatchObject({
      status: "ok",
      parcel: { code: "CC1", state: ParcelState.IN_TRANSIT, steps: [] },
    });
    expect(rpc).toHaveBeenLastCalledWith({
      by: { case: "orderId", value: "o1" },
    });
  });
});
