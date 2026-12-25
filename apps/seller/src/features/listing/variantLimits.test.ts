import { beforeEach, expect, it, vi } from "vitest";

import { saveListingAction } from "./actions";

const rpc = vi.hoisted(() => ({
  createListing: vi.fn(),
  updateListing: vi.fn(),
}));

vi.mock("@connectrpc/connect", async (importOriginal) => {
  const orig = await importOriginal<typeof import("@connectrpc/connect")>();
  return { ...orig, createPromiseClient: () => rpc };
});
vi.mock("@connectrpc/connect-node", () => ({
  createConnectTransport: () => ({}),
}));
vi.mock("@/lib/gateway/session", () => ({
  getToken: vi.fn(() => "test-token"),
  SESSION_COOKIE: "session",
}));

const STOCK_MESSAGE =
  "Tồn kho phân loại phải là số nguyên từ 0 đến 2.147.483.647.";

beforeEach(() => {
  const listing = { id: "l1", title: "Phone", imageKeys: [], variants: [] };
  rpc.createListing.mockReset().mockResolvedValue({ listing });
  rpc.updateListing.mockReset().mockResolvedValue({ listing });
});

function save(id: string, stock: number) {
  const form = new FormData();
  const variants = JSON.stringify([
    { options: [{ group: "color", value: "", customText: "Red" }], stock },
  ]);
  const fields = { id, title: "Phone", price: "1000", stock: "1", variants };
  for (const [name, value] of Object.entries({ ...fields, categoryId: "c1" })) {
    form.set(name, value);
  }
  return saveListingAction({ ok: false, message: "" }, form);
}

it.each([
  ["new", ""],
  ["saved", "l1"],
])(
  "the stock of a new variant of a %s listing has a maximum",
  async (_name, id) => {
    const call = id ? rpc.updateListing : rpc.createListing;
    for (const stock of [2147483648, 1.5, -1]) {
      const refused = await save(id, stock);
      expect(refused.fieldErrors?.variantStock).toBe(STOCK_MESSAGE);
    }
    expect(call).not.toHaveBeenCalled();

    expect((await save(id, 2147483647)).ok).toBe(true);
    expect(call.mock.calls[0][0].listing.variants[0].stock).toBe(2147483647);
  },
);
