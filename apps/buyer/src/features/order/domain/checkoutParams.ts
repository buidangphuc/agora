import { PaymentMethod } from "@fe-platform/contract/platform/payment/v1/payment_pb";

export const CHECKOUT_STEPS = [
  "address",
  "shipping",
  "payment",
  "confirm",
] as const;

export type CheckoutStep = (typeof CHECKOUT_STEPS)[number];

export type RawSearchParams = Record<string, string | string[] | undefined>;

export interface CheckoutState {
  step: CheckoutStep;
  /** Selected address id; only set when it exists in the buyer's list. */
  addr?: string;
  pay: PaymentMethod;
  items: string[];
  sv: Record<string, string>;
  pv?: string;
  /** Use xu; the amount is the server's. */
  xu: boolean;
}

export interface ResolvedCheckout extends CheckoutState {
  /** True when the URL asked for a payment method that is not offered; `pay` is COD then. */
  payUnavailable: boolean;
  /** True when the URL asked for a step (or address) the state cannot satisfy. */
  needsRedirect: boolean;
}

function first(v: string | string[] | undefined): string | undefined {
  const value = Array.isArray(v) ? v[0] : v;
  return value === undefined || value === "" ? undefined : value;
}

function parseItems(v: string | string[] | undefined): string[] {
  const raw = first(v);
  return raw ? raw.split(",").filter((x) => x !== "") : [];
}

function parseSv(v: string | string[] | undefined): Record<string, string> {
  const list = Array.isArray(v) ? v : v === undefined ? [] : [v];
  const out: Record<string, string> = {};
  for (const entry of list) {
    const i = entry.indexOf(":");
    if (i <= 0 || i === entry.length - 1) continue;
    const seller = entry.slice(0, i);
    if (!(seller in out)) out[seller] = entry.slice(i + 1);
  }
  return out;
}

function isStep(v: string | undefined): v is CheckoutStep {
  return CHECKOUT_STEPS.includes(v as CheckoutStep);
}

function parsePay(
  v: string | undefined,
  offered: readonly PaymentMethod[],
): Pick<ResolvedCheckout, "pay" | "payUnavailable"> {
  const pay = offered.find((m) => String(m) === v);
  return {
    pay: pay ?? PaymentMethod.COD,
    payUnavailable: v !== undefined && pay === undefined,
  };
}

export interface AddressRef {
  id: string;
  isDefault?: boolean;
}

/**
 * Validate the checkout search params against the buyer's addresses and the
 * offered payment methods.
 * - an unknown step becomes "address";
 * - every step after "address" needs a valid `addr`; a missing or stale one
 *   (deleted address) sends the buyer back to "address" (needsRedirect);
 * - on "address" the selection falls back to the default (else first) address
 *   so a stale `addr` never reaches the order.
 */
export function resolveCheckout(
  raw: RawSearchParams,
  addresses: readonly AddressRef[],
  offered: readonly PaymentMethod[],
): ResolvedCheckout {
  const rawStep = first(raw.step);
  const requested: CheckoutStep = isStep(rawStep) ? rawStep : "address";
  const rawAddr = first(raw.addr);
  const valid = addresses.some((a) => a.id === rawAddr);
  const fallback = (addresses.find((a) => a.isDefault) ?? addresses[0])?.id;
  const payment = parsePay(first(raw.pay), offered);
  const items = parseItems(raw.items);
  const sv = parseSv(raw.sv);
  const pv = first(raw.pv);
  const xu = first(raw.xu) === "1";

  if (requested !== "address" && !valid) {
    return {
      step: "address",
      addr: fallback,
      ...payment,
      items,
      sv,
      pv,
      xu,
      needsRedirect: true,
    };
  }
  return {
    step: requested,
    addr: valid ? rawAddr : fallback,
    ...payment,
    items,
    sv,
    pv,
    xu,
    needsRedirect: false,
  };
}

/** Canonical query string for a checkout state (ids and promo codes). */
export function checkoutQuery(state: Partial<CheckoutState>): string {
  const q = new URLSearchParams();
  if (state.step) q.set("step", state.step);
  if (state.addr) q.set("addr", state.addr);
  if (state.pay !== undefined) q.set("pay", String(state.pay));
  if (state.items && state.items.length > 0)
    q.set("items", state.items.join(","));
  for (const [seller, code] of Object.entries(state.sv ?? {}))
    q.append("sv", `${seller}:${code}`);
  if (state.pv) q.set("pv", state.pv);
  if (state.xu) q.set("xu", "1");
  return q.toString();
}

export function checkoutHref(state: Partial<CheckoutState>): string {
  return `/checkout?${checkoutQuery(state)}`;
}

export function stepIndex(step: CheckoutStep): number {
  return CHECKOUT_STEPS.indexOf(step);
}
