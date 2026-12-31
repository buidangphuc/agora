import type { ReactElement } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

const getParcel = vi.fn();
const getDeliveryDetails = vi.fn();

vi.mock("@/lib/session", () => ({
  canEdit: async () => true,
  load: async (_next: string, fn: (clients: unknown) => Promise<unknown>) => {
    try {
      const value = await fn({
        logistics: { getParcel },
        order: { getDeliveryDetails },
      });
      return { ok: true, value };
    } catch {
      return { ok: false, code: "unavailable" };
    }
  },
}));
vi.mock("@/lib/provinces", () => ({ loadProvinces: async () => [] }));
vi.mock("@/features/parcels/actions", () => ({
  moveParcelAction: vi.fn(),
  moveParcelsAction: vi.fn(),
}));

import ParcelPage from "./(shipping)/parcels/[code]/page";

afterEach(() => vi.clearAllMocks());

const open = () =>
  ParcelPage({ params: Promise.resolve({ code: "CC1" }) }) as Promise<
    ReactElement<{ parcel?: { code: string }; delivery?: unknown }>
  >;

const parcel = {
  code: "CC1",
  orderId: "order-1",
  version: 1n,
  allowedMoves: [],
};

describe("parcel page", () => {
  it("asks for the delivery details of the order of the parcel", async () => {
    getParcel.mockResolvedValue({ parcel, events: [] });
    getDeliveryDetails.mockResolvedValue({
      recipientName: "Lan",
      items: [],
      erased: false,
    });
    const view = await open();
    expect(getDeliveryDetails).toHaveBeenCalledWith({ orderId: "order-1" });
    expect(view.props.delivery).toMatchObject({ name: "Lan" });
  });

  it("keeps the parcel when the call fails", async () => {
    getParcel.mockResolvedValue({ parcel, events: [] });
    getDeliveryDetails.mockRejectedValue(new Error("audit down"));
    const view = await open();
    expect(view.props.parcel?.code).toBe("CC1");
    expect(view.props.delivery).toBeUndefined();
  });

  it("asks for no address without a parcel", async () => {
    getParcel.mockRejectedValue(new Error("down"));
    await open();
    expect(getDeliveryDetails).not.toHaveBeenCalled();
  });
});
