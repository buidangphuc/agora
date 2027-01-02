import { beforeEach, expect, it, vi } from "vitest";

import { updateListing } from "@/lib/gateway/listings";
import { saveListingAction } from "./actions";

vi.mock("@/lib/gateway/listings", () => ({ updateListing: vi.fn() }));
vi.mock("@/lib/gateway/ai", () => ({}));
vi.mock("next/cache", () => ({ revalidatePath: vi.fn() }));

beforeEach(() => {
  vi.mocked(updateListing)
    .mockReset()
    .mockResolvedValue({ id: "l1", title: "Phone", variants: [] } as never);
});

function save(extra: Record<string, string>) {
  const data = new FormData();
  const fields = {
    id: "l1",
    title: "Phone",
    categoryId: "cat1",
    price: "1000",
    stock: "3",
    ...extra,
  };
  for (const [name, value] of Object.entries(fields)) data.set(name, value);
  return saveListingAction({ ok: false, message: "" }, data);
}

it("passes brand, origin and weight to the update", async () => {
  await save({
    brandCode: "SONY",
    brandOther: " ",
    originCountry: "JP",
    weightGrams: "250",
  });
  expect(vi.mocked(updateListing).mock.calls[0][1]).toMatchObject({
    brandCode: "SONY",
    brandOther: "",
    originCountry: "JP",
    weightGrams: 250,
  });
});

it("refuses a weight outside the limit before any call", async () => {
  const state = await save({ weightGrams: "1000001" });
  expect(state.fieldErrors?.weightGrams).toBeDefined();
  expect(updateListing).not.toHaveBeenCalled();
});
