import type { WireTrackBeacon } from "./schema";

function gatewayUrl(): string {
  const url = process.env.NEXT_PUBLIC_GATEWAY_URL?.trim();
  return url && url.length > 0 ? url : "http://localhost:8080";
}

const RETRY_DELAY_MS = 1000;
const MAX_REQUEST_EVENTS = 100;
const MAX_REQUEST_BYTES = 64 * 1024;

function splitRequests(batch: WireTrackBeacon[]): string[] {
  const encoder = new TextEncoder();
  const bodies: string[] = [];
  let events: string[] = [];
  let size = 2;
  for (const beacon of batch) {
    const event = JSON.stringify(beacon);
    const bytes = encoder.encode(event).byteLength;
    if (
      events.length > 0 &&
      (events.length === MAX_REQUEST_EVENTS ||
        size + 1 + bytes > MAX_REQUEST_BYTES)
    ) {
      bodies.push(`[${events.join(",")}]`);
      events = [];
      size = 2;
    }
    size += bytes + (events.length > 0 ? 1 : 0);
    events.push(event);
  }
  if (events.length > 0) bodies.push(`[${events.join(",")}]`);
  return bodies;
}

class BeaconQueue {
  private buffer: WireTrackBeacon[] = [];
  private flushTimer: ReturnType<typeof setTimeout> | null = null;
  private readonly maxBatchSize = 20;
  private readonly flushIntervalMs = 2000;

  constructor() {
    if (typeof window !== "undefined") {
      window.addEventListener("visibilitychange", () => {
        if (document.visibilityState === "hidden") {
          this.flush();
        }
      });
      window.addEventListener("beforeunload", () => {
        this.flush();
      });
    }
  }

  public enqueue(beacon: WireTrackBeacon): void {
    this.buffer.push(beacon);
    if (this.buffer.length >= this.maxBatchSize) {
      this.flush();
    } else {
      this.scheduleFlush();
    }
  }

  public enqueueBatch(beacons: WireTrackBeacon[]): void {
    if (beacons.length === 0) return;
    this.buffer.push(...beacons);
    if (this.buffer.length >= this.maxBatchSize) {
      this.flush();
    } else {
      this.scheduleFlush();
    }
  }

  private scheduleFlush(): void {
    if (this.flushTimer !== null) return;
    this.flushTimer = setTimeout(() => {
      this.flush();
    }, this.flushIntervalMs);
  }

  public flush(): void {
    if (this.flushTimer !== null) {
      clearTimeout(this.flushTimer);
      this.flushTimer = null;
    }
    if (this.buffer.length === 0) return;

    const batch = this.buffer.splice(0, this.buffer.length);
    for (const body of splitRequests(batch)) this.send(body);
  }

  private send(body: string): void {
    const url = `${gatewayUrl().replace(/\/$/, "")}/api/track`;

    try {
      if (typeof navigator !== "undefined" && navigator.sendBeacon) {
        const blob = new Blob([body], { type: "text/plain;charset=UTF-8" });
        if (navigator.sendBeacon(url, blob)) return;
      }
    } catch {
      // Fall through to fetch
    }

    this.postWithRetry(url, body, true);
  }

  /**
   * fetch fallback. A network error re-sends once after RETRY_DELAY_MS with the
   * same body, so the same eventIds dedupe at the gateway/warehouse.
   */
  private postWithRetry(url: string, body: string, canRetry: boolean): void {
    try {
      void fetch(url, {
        method: "POST",
        keepalive: true,
        credentials: "include",
        headers: { "Content-Type": "text/plain;charset=UTF-8" },
        body,
      }).catch(() => {
        if (!canRetry) return; // Best-effort: swallow the second failure
        setTimeout(() => this.postWithRetry(url, body, false), RETRY_DELAY_MS);
      });
    } catch {
      // Never throw into caller
    }
  }
}

export const beaconQueue = new BeaconQueue();
