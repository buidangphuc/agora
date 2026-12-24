import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { WireTrackBeacon } from "./schema";

const MAX_EVENTS = 100;
const MAX_BYTES = 64 * 1024;

const beacon = (n: number, path = "/"): WireTrackBeacon => ({
  eventId: `event-${n}`,
  type: "impression",
  listingId: `listing-${n}`,
  sessionId: "session",
  anonymousId: "visitor",
  path,
  referrer: "",
  position: n,
  query: "",
});

const beacons = (from: number, count: number, path?: string) =>
  Array.from({ length: count }, (_, i) => beacon(from + i, path));

const ids = (list: WireTrackBeacon[]) => list.map((b) => b.eventId);

describe("collector limits per request", () => {
  let fetchMock: ReturnType<typeof vi.fn>;

  beforeEach(() => {
    vi.useFakeTimers();
    vi.resetModules();
    fetchMock = vi.fn().mockResolvedValue({ ok: true, status: 202 });
    vi.stubGlobal("fetch", fetchMock);
    vi.stubGlobal("navigator", { sendBeacon: () => false });
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  const bodies = (): string[] => fetchMock.mock.calls.map((c) => c[1].body);
  const sizes = () => bodies().map((b) => JSON.parse(b).length);
  const sentIds = () => bodies().flatMap((b) => ids(JSON.parse(b)));
  const bytes = () =>
    bodies().map((b) => new TextEncoder().encode(b).byteLength);

  it.each([
    [100, [100]],
    [101, [100, 1]],
    [199, [100, 99]],
    [201, [100, 100, 1]],
  ])(
    "a buffer of %i events leaves in requests of %j",
    async (total, expected) => {
      const { beaconQueue } = await import("./queue");
      const all = beacons(0, total);
      for (const b of all.slice(0, 19)) beaconQueue.enqueue(b);
      expect(fetchMock).not.toHaveBeenCalled();
      beaconQueue.enqueueBatch(all.slice(19));

      expect(sizes()).toEqual(expected);
      expect(sentIds()).toEqual(ids(all));
    },
  );

  it.each([
    ["ASCII paths", "/".padEnd(512, "a")],
    ["Vietnamese paths", "/".padEnd(512, "ệ")],
  ])("%s never push a request over 64 KiB", async (_, path) => {
    const { beaconQueue } = await import("./queue");
    const all = beacons(0, 119, path);
    for (const b of all.slice(0, 19)) beaconQueue.enqueue(b);
    beaconQueue.enqueueBatch(all.slice(19));

    expect(Math.max(...sizes())).toBeLessThanOrEqual(MAX_EVENTS);
    expect(Math.max(...bytes())).toBeLessThanOrEqual(MAX_BYTES);
    expect(sentIds()).toEqual(ids(all));
  });

  it("a request of exactly 64 KiB stays whole and one more byte splits it", async () => {
    const { beaconQueue } = await import("./queue");
    const [first, last] = [beacons(0, 19), beacon(19)];
    const used = JSON.stringify([...first, last]).length;
    const filled = (extra: number) => ({
      ...last,
      path: "/".padEnd(1 + MAX_BYTES - used + extra, "a"),
    });

    beaconQueue.enqueueBatch([...first, filled(0)]);
    expect(bytes()).toEqual([MAX_BYTES]);

    fetchMock.mockClear();
    beaconQueue.enqueueBatch([...first, filled(1)]);
    expect(sizes()).toEqual([19, 1]);
  });
});
