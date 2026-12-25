import { beforeEach, describe, expect, it, vi } from "vitest";

import { saveListingAction } from "@/features/listing/actions";
import { createAdCampaignAction, createBundleAction } from "./actions";

const rpc = vi.hoisted(() => ({
  createListing: vi.fn(),
  updateListing: vi.fn(),
  createBundle: vi.fn(),
  createAdCampaign: vi.fn(),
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
  getPrincipal: vi.fn(() => null),
  SESSION_COOKIE: "session",
}));

interface Outcome {
  ok: boolean;
  field?: string;
  sent: bigint | undefined;
}

function saveListing(fields: Record<string, string>) {
  const form = new FormData();
  const base = { title: "Phone", price: "1000", stock: "1", categoryId: "c1" };
  for (const [name, value] of Object.entries({ ...base, ...fields })) {
    form.set(name, value);
  }
  return saveListingAction({ ok: false, message: "" }, form);
}

const red = [{ group: "color", value: "", customText: "Red" }];
const variants = (amount: string) =>
  `[{"options":[{"group":"color","value":"","customText":"Red"}],"price":1000},{"options":[{"group":"color","value":"","customText":"Blue"}],"price":${amount}}]`;

const senders: Record<string, (amount: string) => Promise<Outcome>> = {
  "new listing price": async (amount) => {
    const res = await saveListing({ price: amount });
    return {
      ok: res.ok,
      field: res.fieldErrors?.price,
      sent: rpc.createListing.mock.calls[0]?.[0].listing.price,
    };
  },
  "saved listing price": async (amount) => {
    const res = await saveListing({ id: "l1", price: amount });
    return {
      ok: res.ok,
      field: res.fieldErrors?.price,
      sent: rpc.updateListing.mock.calls[0]?.[0].listing.price,
    };
  },
  "new variant price": async (amount) => {
    const res = await saveListing({ variants: variants(amount) });
    return {
      ok: res.ok,
      field: res.fieldErrors?.variantPrice,
      sent: rpc.createListing.mock.calls[0]?.[0].listing.variants[1].price,
    };
  },
  "saved variant price": async (amount) => {
    const res = await saveListing({ id: "l1", variants: variants(amount) });
    return {
      ok: res.ok,
      field: res.fieldErrors?.variantPrice,
      sent: rpc.updateListing.mock.calls[0]?.[0].listing.variants[1].price,
    };
  },
  "combo price": async (amount) => {
    const res = await createBundleAction("Combo", ["a", "b"], Number(amount));
    return {
      ok: res.ok,
      field: res.ok ? undefined : res.error,
      sent: rpc.createBundle.mock.calls[0]?.[0].bundlePrice,
    };
  },
  "ad budget": async (amount) => {
    const res = await createAdCampaignAction("l1", Number(amount), 500);
    return {
      ok: res.ok,
      field: res.ok ? undefined : res.error,
      sent: rpc.createAdCampaign.mock.calls[0]?.[0].budget,
    };
  },
  "ad bid": async (amount) => {
    const res = await createAdCampaignAction("l1", 9e15, Number(amount));
    return {
      ok: res.ok,
      field: res.ok ? undefined : res.error,
      sent: rpc.createAdCampaign.mock.calls[0]?.[0].bid,
    };
  },
};

function resetRpc() {
  const stamps = { createdAt: undefined, updatedAt: undefined };
  const listing = { id: "l1", title: "Phone", imageKeys: [], variants: [] };
  rpc.createListing.mockReset().mockResolvedValue({ listing });
  rpc.updateListing.mockReset().mockResolvedValue({ listing });
  rpc.createBundle
    .mockReset()
    .mockResolvedValue({ bundle: { id: "b1", listingIds: [], ...stamps } });
  rpc.createAdCampaign
    .mockReset()
    .mockResolvedValue({ campaign: { id: "ad1", ...stamps } });
}

function random(seed: number) {
  let state = seed;
  return (bound: number) => {
    state = (Math.imul(state, 1664525) + 1013904223) >>> 0;
    return Math.floor((state / 2 ** 32) * bound);
  };
}

function typedAmounts(seed: number, count: number): string[] {
  const next = random(seed);
  return Array.from({ length: count }, () => {
    const whole = 500 + next(10 ** (3 + next(7)));
    return next(2) === 0 ? `${whole}` : `${whole}.${1 + next(9)}`;
  });
}

describe.each(Object.entries(senders))("%s", (name, send) => {
  const [highest, over] = /listing|variant/.test(name)
    ? ["1000000000000", "1000000000001"]
    : ["9007199254740991", "9007199254740993"];
  beforeEach(resetRpc);

  it.each(["500", "501", "29999", "29990001", highest])(
    "%s is sent unchanged",
    async (amount) => {
      expect(await send(amount)).toEqual({
        ok: true,
        field: undefined,
        sent: BigInt(amount),
      });
    },
  );

  it.each(["500.4", "500.5", "29990.9", over, "9007199254740993"])(
    "%s is refused with a message and nothing is sent",
    async (amount) => {
      const outcome = await send(amount);
      expect(outcome).toMatchObject({ ok: false, sent: undefined });
      expect(outcome.field).toEqual(expect.stringMatching(/\S/));
    },
  );

  it("any typed amount is sent exactly or refused", async () => {
    for (const amount of typedAmounts(20261224, 200)) {
      resetRpc();
      const { ok, sent } = await send(amount);
      const whole = !amount.includes(".");
      expect({ amount, ok, sent }).toEqual({
        amount,
        ok: whole,
        sent: whole ? BigInt(amount) : undefined,
      });
    }
  });
});

it("a variant without its own price is sent with 0, the price of the listing", async () => {
  resetRpc();
  const res = await saveListing({
    variants: JSON.stringify([{ options: red }]),
  });
  expect(res.ok).toBe(true);
  expect(rpc.createListing.mock.calls[0][0].listing.variants[0].price).toBe(0n);
});
