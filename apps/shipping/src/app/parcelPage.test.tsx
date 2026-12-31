import { type ReactElement, Suspense } from "react";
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
    ReactElement<{ parcel?: { code: string }; delivery?: Boundary }>
  >;

type Block = ReactElement<
  Record<string, unknown>,
  (props: unknown) => Promise<ReactElement<{ delivery?: unknown }>>
>;
type Boundary = ReactElement<{ children: Block }>;

const addressOf = async (view: Awaited<ReturnType<typeof open>>) => {
  const block = view.props.delivery?.props.children;
  return (await block?.type(block.props))?.props.delivery;
};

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
    const address = await addressOf(await open());
    expect(getDeliveryDetails).toHaveBeenCalledWith({ orderId: "order-1" });
    expect(address).toMatchObject({ name: "Lan" });
  });

  it("keeps the parcel when the call fails", async () => {
    getParcel.mockResolvedValue({ parcel, events: [] });
    getDeliveryDetails.mockRejectedValue(new Error("audit down"));
    const view = await open();
    expect(view.props.parcel?.code).toBe("CC1");
    expect(await addressOf(view)).toBeUndefined();
  });

  it("shows the parcel before the address arrives", async () => {
    getParcel.mockResolvedValue({ parcel, events: [] });
    getDeliveryDetails.mockReturnValue(new Promise(() => {}));
    const view = await open();
    expect(view.props.parcel?.code).toBe("CC1");
    expect(view.props.delivery?.type).toBe(Suspense);
    expect(view.props.delivery?.key).toBe("1");
  });

  it("asks for no address without a parcel", async () => {
    getParcel.mockRejectedValue(new Error("down"));
    await open();
    expect(getDeliveryDetails).not.toHaveBeenCalled();
  });
});
