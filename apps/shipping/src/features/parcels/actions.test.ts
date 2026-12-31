import { Code, ConnectError } from "@connectrpc/connect";
import {
  MoveRefusal,
  ParcelReason,
  ParcelState,
} from "@fe-platform/contract/platform/logistics/v1/logistics_pb";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { FakeJar, notFound, redirect, token } from "@/test/next";

const jar = new FakeJar();
const moveParcel = vi.fn();
const moveParcels = vi.fn();

vi.mock("next/headers", () => ({
  cookies: async () => jar,
  headers: async () => jar.headers(),
}));
vi.mock("next/navigation", () => ({ redirect, notFound }));
vi.mock("next/cache", () => ({ revalidatePath: vi.fn() }));
vi.mock("@/lib/clients", () => ({
  makeClients: () => ({ logistics: { moveParcel, moveParcels } }),
}));

import { moveParcelAction, moveParcelsAction } from "./actions";

const move = (code: string) => ({
  code,
  toState: ParcelState.DELIVERY_FAILED,
  expectedVersion: 3,
  reason: ParcelReason.NO_ANSWER,
  note: "gọi 2 lần",
  requestKey: `key-${code}`,
});

beforeEach(() => {
  jar.reset();
  vi.clearAllMocks();
  jar.set("shipping_session", token(["shipment.view", "shipment.edit"]));
});

describe("moving parcels", () => {
  it("sends the whole move as it was frozen", async () => {
    moveParcel.mockResolvedValue({
      result: { code: "CC1", outcome: { case: "parcel", value: {} } },
    });
    await expect(moveParcelAction(move("CC1"))).resolves.toEqual({
      ok: true,
      results: [{ code: "CC1", refusal: null }],
    });
    expect(moveParcel).toHaveBeenCalledWith({
      ...move("CC1"),
      expectedVersion: 3n,
    });
  });

  it("answers one result for each parcel, a refusal included", async () => {
    moveParcels.mockResolvedValue({
      results: [
        { code: "CC1", outcome: { case: "parcel", value: {} } },
        {
          code: "CC2",
          outcome: { case: "refusal", value: MoveRefusal.VERSION_CHANGED },
        },
      ],
    });
    await expect(
      moveParcelsAction([move("CC1"), move("CC2")]),
    ).resolves.toEqual({
      ok: true,
      results: [
        { code: "CC1", refusal: null },
        { code: "CC2", refusal: MoveRefusal.VERSION_CHANGED },
      ],
    });
  });

  it("needs shipment.edit", async () => {
    jar.set("shipping_session", token(["shipment.view"]));
    await expect(moveParcelAction(move("CC1"))).resolves.toEqual({
      ok: false,
      problem: "forbidden",
    });
    expect(moveParcel).not.toHaveBeenCalled();
  });

  it("takes at most 50 moves", async () => {
    const many = Array.from({ length: 51 }, (_, i) => move(`CC${i}`));
    await expect(moveParcelsAction(many)).resolves.toEqual({
      ok: false,
      problem: "invalid",
    });
    expect(moveParcels).not.toHaveBeenCalled();
  });

  it("says that some may have moved when the call runs out of time", async () => {
    moveParcels.mockRejectedValue(
      new ConnectError("late", Code.DeadlineExceeded),
    );
    await expect(moveParcelsAction([move("CC1")])).resolves.toEqual({
      ok: false,
      problem: "partial",
    });
  });

  it("says that the service is down without claiming more", async () => {
    moveParcels.mockRejectedValue(new ConnectError("down", Code.Unavailable));
    await expect(moveParcelsAction([move("CC1")])).resolves.toEqual({
      ok: false,
      problem: "unavailable",
    });
  });

  it("says that one parcel may have moved when the call runs out of time", async () => {
    moveParcel.mockRejectedValue(
      new ConnectError("late", Code.DeadlineExceeded),
    );
    await expect(moveParcelAction(move("CC1"))).resolves.toEqual({
      ok: false,
      problem: "uncertain",
    });
  });

  it("says that some may have moved when the whole call fails", async () => {
    moveParcels.mockRejectedValue(new ConnectError("boom", Code.Internal));
    await expect(moveParcelsAction([move("CC1")])).resolves.toEqual({
      ok: false,
      problem: "partial",
    });
  });
});
