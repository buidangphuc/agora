import { Code, ConnectError } from "@connectrpc/connect";
import { revalidatePath } from "next/cache";
import { beforeEach, expect, it, vi } from "vitest";

import { batchUpdateOffers } from "@/lib/gateway/listings-offers";
import { updateOffersAction } from "./offerActions";

vi.mock("next/cache", () => ({ revalidatePath: vi.fn() }));
vi.mock("@/lib/gateway/listings-offers", () => ({
  batchUpdateOffers: vi.fn(),
}));

const changes = [
  { listingId: "l1", variantId: "", price: { price: 5, expected: 4 } },
];

beforeEach(() => vi.clearAllMocks());

it("returns the results and refreshes the table", async () => {
  const results = [
    {
      listingId: "l1",
      variantId: "",
      status: "ok" as const,
      price: 5,
      stock: 1,
    },
  ];
  vi.mocked(batchUpdateOffers).mockResolvedValue(results);
  expect(await updateOffersAction("k", changes)).toEqual({ ok: true, results });
  expect(batchUpdateOffers).toHaveBeenCalledWith("k", changes);
  expect(revalidatePath).toHaveBeenCalledWith("/seller");
});

it("tells a lost answer from a refusal", async () => {
  const answerOf = async (err: unknown) => {
    vi.mocked(batchUpdateOffers).mockRejectedValue(err);
    return updateOffersAction("k", changes);
  };
  for (const code of [
    Code.InvalidArgument,
    Code.PermissionDenied,
    Code.Unauthenticated,
  ]) {
    expect(await answerOf(new ConnectError("no", code))).toEqual({
      ok: false,
      error: expect.any(String),
    });
  }
  for (const err of [
    new ConnectError("late", Code.DeadlineExceeded),
    new ConnectError("down", Code.Unavailable),
    new Error("network"),
  ]) {
    expect(await answerOf(err)).toMatchObject({ ok: false, unanswered: true });
  }
});
