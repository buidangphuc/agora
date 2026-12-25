import { beforeEach, describe, expect, it, vi } from "vitest";

import { magicListing } from "./ai.js";
import { makeClients } from "./client.js";

vi.mock("./client.js", () => ({ makeClients: vi.fn() }));
vi.mock("./session.js", () => ({
  getToken: vi.fn(() => "test-token"),
  SESSION_COOKIE: "session",
}));

function stubAi(rpcs: Record<string, ReturnType<typeof vi.fn>>) {
  const ai = {
    magicListing: vi.fn(),
    ...rpcs,
  };
  vi.mocked(makeClients).mockReturnValue({ ai } as never);
  return ai;
}

beforeEach(() => vi.clearAllMocks());

describe("ai gateway wrapper", () => {
  it("magicListing maps hints to the request and numbers the price range", async () => {
    const ai = stubAi({
      magicListing: vi.fn().mockResolvedValue({
        generatedTitle: "T",
        generatedDescription: "D",
        suggestedCategoryId: "c1",
        suggestedPriceMin: 100n,
        suggestedPriceMax: 200n,
        highlightTags: ["a"],
        comparableCount: 6,
      }),
    });
    const res = await magicListing("hint", "cat", "img");
    expect(ai.magicListing).toHaveBeenCalledWith({
      titleHint: "hint",
      categoryHint: "cat",
      imageUrl: "img",
    });
    expect(res).toMatchObject({
      generatedTitle: "T",
      suggestedPriceMin: 100,
      suggestedPriceMax: 200,
      comparableCount: 6,
    });
  });

  // Scenario: Shown beacon carries provenance (gateway mapping)
  it("magicListing maps request id and model version into the view model", async () => {
    stubAi({
      magicListing: vi.fn().mockResolvedValue({
        generatedTitle: "T",
        generatedDescription: "D",
        suggestedCategoryId: "c1",
        suggestedPriceMin: 100n,
        suggestedPriceMax: 200n,
        highlightTags: [],
        requestId: "req-1",
        modelVersion: "mock:v1",
      }),
    });
    const res = await magicListing("hint");
    expect(res.requestId).toBe("req-1");
    expect(res.modelVersion).toBe("mock:v1");
  });

  // Scenario: Older ai returns no provenance (gateway mapping)
  it("magicListing keeps empty provenance empty and never invents an id", async () => {
    stubAi({
      magicListing: vi.fn().mockResolvedValue({
        generatedTitle: "T",
        generatedDescription: "D",
        suggestedCategoryId: "c1",
        suggestedPriceMin: 100n,
        suggestedPriceMax: 200n,
        highlightTags: [],
        requestId: "",
        modelVersion: "",
      }),
    });
    const res = await magicListing("hint");
    expect(res.requestId).toBe("");
    expect(res.modelVersion).toBe("");
  });
});
