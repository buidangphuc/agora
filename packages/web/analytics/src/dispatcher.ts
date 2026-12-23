import { pushDataLayer } from "./data-layer";
import { ga4ToInternal, readGaClientId } from "./map";
import { beaconQueue } from "./queue";
import type { EcommerceParams, GA4EventName, WireTrackBeacon } from "./schema";

const ANONYMOUS_ID_KEY = "bds_anonymous_id";
const SESSION_ID_KEY = "bds_session_id";

export function randomId(): string {
  try {
    if (typeof crypto !== "undefined" && crypto.randomUUID) {
      return crypto.randomUUID();
    }
  } catch {
    // Fall through
  }
  // UUID v4 shape, so the gateway still accepts it as an eventId.
  return "xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx".replace(/[xy]/g, (c) => {
    const r = Math.floor(Math.random() * 16);
    return (c === "x" ? r : (r & 0x3) | 0x8).toString(16);
  });
}

function safeStorage(kind: "local" | "session"): Storage | undefined {
  try {
    return kind === "local" ? window.localStorage : window.sessionStorage;
  } catch {
    return undefined;
  }
}

function persistentId(storage: Storage | undefined, key: string): string {
  if (!storage) return "";
  try {
    const existing = storage.getItem(key);
    if (existing) return existing;
    const id = randomId();
    storage.setItem(key, id);
    return id;
  } catch {
    return "";
  }
}

/**
 * Dispatch an ecommerce interaction event across all destinations (dataLayer + in-house edge).
 * Never throws into caller. Safe during SSR.
 */
export function trackEcommerce(
  name: GA4EventName,
  params: EcommerceParams = {},
): void {
  if (typeof window === "undefined") return;

  try {
    // 1. Push to window.dataLayer for GTM / GA4
    // purchase is relayed server-side; the browser never pushes it.
    if (name !== "purchase") pushDataLayer(name, params);

    // 2. Build WireTrackBeacon(s) for in-house Edge Gateway (/api/track -> Kafka)
    const anonymousId = persistentId(safeStorage("local"), ANONYMOUS_ID_KEY);
    const sessionId = persistentId(safeStorage("session"), SESSION_ID_KEY);
    const path =
      params.path ??
      (typeof location !== "undefined" ? location.pathname : "") ??
      "";
    const referrer =
      params.referrer ??
      (typeof document !== "undefined" ? document.referrer : "") ??
      "";
    const query = params.query ?? "";
    const internalEventType = ga4ToInternal(name);

    const items = params.items && params.items.length > 0 ? params.items : [];

    if (items.length > 0) {
      // Fan-out: 1 row per item with shared eventGroupId (Decision D3)
      const eventGroupId = params.eventGroupId || randomId();
      const beacons: WireTrackBeacon[] = items.map((it) => {
        const gaClientId = readGaClientId();
        return {
          eventId: randomId(),
          type: internalEventType,
          listingId: it.itemId,
          sessionId,
          anonymousId,
          path,
          referrer,
          position: it.index ?? 0,
          query,
          ...(it.placementId ? { placementId: it.placementId } : {}),
          ...(it.impressionId || params.impressionId
            ? { impressionId: it.impressionId || params.impressionId }
            : {}),
          ...(it.modelVersion || params.modelVersion
            ? { modelVersion: it.modelVersion || params.modelVersion }
            : {}),
          ...(params.properties ? { properties: params.properties } : {}),
          ...(params.currency ? { currency: params.currency } : {}),
          ...(typeof params.value === "number"
            ? { value: Math.round(params.value) }
            : {}),
          ...(typeof it.price === "number"
            ? { price: Math.round(it.price) }
            : {}),
          ...(typeof it.quantity === "number" ? { quantity: it.quantity } : {}),
          ...(params.transactionId
            ? { transactionId: params.transactionId }
            : {}),
          ...(params.coupon ? { coupon: params.coupon } : {}),
          ...(it.itemCategory ? { itemCategory: it.itemCategory } : {}),
          ...(it.itemListId ? { itemListId: it.itemListId } : {}),
          ...(it.itemListName ? { itemListName: it.itemListName } : {}),
          eventGroupId,
          ...(params.shippingTier ? { shippingTier: params.shippingTier } : {}),
          ...(params.paymentType ? { paymentType: params.paymentType } : {}),
          ...(gaClientId ? { gaClientId } : {}),
        };
      });

      beaconQueue.enqueueBatch(beacons);
    } else {
      // Single event (e.g. general page view or empty cart view)
      const gaClientId = readGaClientId();
      const beacon: WireTrackBeacon = {
        eventId: randomId(),
        type: internalEventType,
        listingId: "",
        sessionId,
        anonymousId,
        path,
        referrer,
        position: 0,
        query,
        ...(params.impressionId ? { impressionId: params.impressionId } : {}),
        ...(params.modelVersion ? { modelVersion: params.modelVersion } : {}),
        ...(params.properties ? { properties: params.properties } : {}),
        ...(params.currency ? { currency: params.currency } : {}),
        ...(typeof params.value === "number"
          ? { value: Math.round(params.value) }
          : {}),
        ...(params.transactionId
          ? { transactionId: params.transactionId }
          : {}),
        ...(params.coupon ? { coupon: params.coupon } : {}),
        ...(params.shippingTier ? { shippingTier: params.shippingTier } : {}),
        ...(params.paymentType ? { paymentType: params.paymentType } : {}),
        ...(gaClientId ? { gaClientId } : {}),
      };
      beaconQueue.enqueue(beacon);
    }
  } catch {
    // Telemetry must never disrupt UI
  }
}
