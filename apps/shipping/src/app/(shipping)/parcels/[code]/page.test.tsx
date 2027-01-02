import { beforeEach, describe, expect, it, vi } from "vitest";

const { load } = vi.hoisted(() => ({ load: vi.fn() }));
vi.mock("@/lib/session", () => ({ load, canEdit: vi.fn(async () => false) }));
vi.mock("next/navigation", () => ({ notFound: vi.fn() }));
vi.mock("./ParcelDelivery", () => ({ ParcelDelivery: () => null }));

import ParcelPage from "./page";

const open = (sp: Record<string, string>) =>
  ParcelPage({
    params: Promise.resolve({ code: "CC1" }),
    searchParams: Promise.resolve(sp),
  });

beforeEach(() => {
  load.mockReset();
  load.mockResolvedValue({ ok: false, code: "unavailable" });
});

describe("the sign-in of a parcel page", () => {
  it("keeps the list the parcel was opened from", async () => {
    await open({ from: "/parcels?state=6" });
    expect(load.mock.calls[0]?.[0]).toBe(
      `/parcels/CC1?from=${encodeURIComponent("/parcels?state=6")}`,
    );
  });

  it("returns to the bare parcel without a list", async () => {
    await open({ from: "https://elsewhere.invalid" });
    expect(load.mock.calls[0]?.[0]).toBe("/parcels/CC1");
  });
});
