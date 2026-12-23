import { beforeEach, describe, expect, it, vi } from "vitest";

const { enqueue, enqueueBatch } = vi.hoisted(() => ({
  enqueue: vi.fn(),
  enqueueBatch: vi.fn(),
}));
vi.mock("./queue", () => ({ beaconQueue: { enqueue, enqueueBatch } }));
vi.mock("./data-layer", () => ({ pushDataLayer: vi.fn() }));

import { type AiTrackerOptions, createAiTracker } from "./ai";

type Provenance = { impressionId?: string; modelVersion?: string };
const impressionId = (p: Provenance) => p.impressionId;
const MODES: AiTrackerOptions<Provenance>["attachTo"][] = ["event", "item"];

function queued(): Array<Record<string, unknown>> {
  return [
    ...enqueue.mock.calls.map((c) => c[0]),
    ...enqueueBatch.mock.calls.flatMap((c) => c[0]),
  ];
}

beforeEach(() => {
  enqueue.mockClear();
  enqueueBatch.mockClear();
  vi.resetModules();
  vi.doUnmock("./dispatcher");
});

// Scenario: The helper sends only allowlisted keys
describe.each(MODES)(
  "trackAiInteraction with provenance on the %s",
  (attachTo) => {
    const trackAiInteraction = createAiTracker({ attachTo, impressionId });

    it("sends only surface and action (listing id on the beacon, no other key)", () => {
      trackAiInteraction("magic_listing", "accepted", "lst_1");
      const beacons = queued();
      expect(beacons).toHaveLength(1);
      expect(beacons[0].type).toBe("ai_interaction");
      expect(beacons[0].listingId).toBe("lst_1");
      expect(beacons[0].properties).toEqual({
        surface: "magic_listing",
        action: "accepted",
      });
      expect(Object.keys(beacons[0].properties as object).sort()).toEqual([
        "action",
        "surface",
      ]);
      // No model/placement attribution keys leak onto the beacon.
      for (const k of ["placementId", "modelVersion", "impressionId"]) {
        expect(beacons[0]).not.toHaveProperty(k);
      }
    });

    it("sends only surface and action without a listing id (no listing on the beacon)", () => {
      trackAiInteraction("assistant", "shown");
      const beacons = queued();
      expect(beacons).toHaveLength(1);
      expect(beacons[0].type).toBe("ai_interaction");
      expect(beacons[0].listingId).toBe("");
      expect(beacons[0].properties).toEqual({
        surface: "assistant",
        action: "shown",
      });
    });

    it("sends only surface and action through trackEcommerce('ai_interaction')", async () => {
      const trackEcommerce = vi.fn();
      vi.doMock("./dispatcher", () => ({ trackEcommerce }));
      const track = (await import("./ai")).createAiTracker({
        attachTo,
        impressionId,
      });
      track("review_summary", "shown", "lst_2");
      expect(trackEcommerce).toHaveBeenCalledTimes(1);
      const [name, params] = trackEcommerce.mock.calls[0];
      expect(name).toBe("ai_interaction");
      expect(params.properties).toEqual({
        surface: "review_summary",
        action: "shown",
      });
      expect(params.items).toEqual([{ itemId: "lst_2" }]);
    });

    // Scenario: A failing tracker never breaks the AI action
    it("swallows tracker failure", async () => {
      const trackEcommerce = vi.fn(() => {
        throw new Error("tracker down");
      });
      vi.doMock("./dispatcher", () => ({ trackEcommerce }));
      const track = (await import("./ai")).createAiTracker({
        attachTo,
        impressionId,
      });
      expect(() => track("chat_copilot", "edited", "lst_3")).not.toThrow();
      expect(trackEcommerce).toHaveBeenCalled();
    });

    it("swallows tracker failure when sendBeacon is unavailable", () => {
      enqueue.mockImplementation(() => {
        throw new Error("no sendBeacon");
      });
      try {
        expect(() =>
          trackAiInteraction("assistant", "accepted", "l"),
        ).not.toThrow();
      } finally {
        enqueue.mockReset();
      }
    });
  },
);

describe("where the provenance goes", () => {
  const prov = { impressionId: "r1", modelVersion: "m1" };

  it("stays on a single beacon without a group when attached to the event", () => {
    createAiTracker({ attachTo: "event", impressionId })(
      "assistant",
      "shown",
      undefined,
      prov,
    );
    expect(enqueueBatch).not.toHaveBeenCalled();
    expect(enqueue.mock.calls[0][0]).toMatchObject({ listingId: "", ...prov });
    expect(enqueue.mock.calls[0][0]).not.toHaveProperty("eventGroupId");
  });

  it("sends an item with an empty listing id when attached to the item", () => {
    createAiTracker({ attachTo: "item", impressionId })(
      "magic_listing",
      "shown",
      undefined,
      prov,
    );
    expect(enqueue).not.toHaveBeenCalled();
    const [beacon] = enqueueBatch.mock.calls[0][0];
    expect(beacon).toMatchObject({ listingId: "", ...prov });
    expect(beacon.eventGroupId).toBeTruthy();
  });
});
