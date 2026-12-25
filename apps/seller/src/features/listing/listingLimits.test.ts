import { beforeEach, expect, it, vi } from "vitest";

import { createListing } from "@/lib/gateway/listings";
import { saveListingAction } from "./actions";

vi.mock("@/lib/gateway/listings", () => ({ createListing: vi.fn() }));
vi.mock("@/lib/gateway/ai", () => ({}));

beforeEach(() => {
  vi.mocked(createListing)
    .mockReset()
    .mockResolvedValue({ id: "l1", title: "Phone" } as never);
});

function save(stock: string) {
  const form = new FormData();
  const fields = { title: "Phone", price: "1000", stock, categoryId: "c1" };
  for (const [name, value] of Object.entries(fields)) form.set(name, value);
  return saveListingAction({ ok: false, message: "" }, form);
}

it.each([
  ["2147483648", "Tồn kho tối đa là 2.147.483.647."],
  ["1.5", "Tồn kho không hợp lệ."],
])("the initial stock %s is refused before any call", async (stock, text) => {
  expect((await save(stock)).fieldErrors).toEqual({ stock: text });
  expect(createListing).not.toHaveBeenCalled();
});

it("the highest initial stock is sent unchanged", async () => {
  expect((await save("2147483647")).ok).toBe(true);
  expect(vi.mocked(createListing).mock.calls[0][0].stock).toBe(2147483647);
});
