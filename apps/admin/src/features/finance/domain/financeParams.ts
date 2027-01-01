import type { PaymentLookupField } from "@/lib/gateway/payments";

export const PAYMENTS_PATH = "/admin/payments";
export const WALLETS_PATH = "/admin/wallets";
export const DEBTS_PATH = "/admin/debts";
export const ADJUSTMENTS_PATH = "/admin/adjustments";
export const REFUND_REASON_MAX = 200;

const MAX_ID = 128;
const MAX_CURSOR = 512;
const REFUND_ID = /^[A-Za-z0-9._:-]{1,64}$/;

type Raw = Record<string, string | string[] | undefined>;

function first(v: string | string[] | undefined): string {
  return (Array.isArray(v) ? v[0] : v)?.trim() ?? "";
}

const idOf = (v: string | string[] | undefined) => {
  const id = first(v);
  return id.length <= MAX_ID ? id : "";
};

export function paymentsHref(field: PaymentLookupField, id: string): string {
  return `${PAYMENTS_PATH}?${new URLSearchParams({ [field]: id })}`;
}

export function parsePaymentParams(sp: Raw): {
  field: PaymentLookupField;
  id: string;
  submitted: boolean;
} {
  const by = first(sp.by);
  if (by) {
    return {
      field: by === "payment" ? "payment" : "order",
      id: idOf(sp.id),
      submitted: true,
    };
  }
  const payment = idOf(sp.payment);
  return payment
    ? { field: "payment", id: payment, submitted: false }
    : { field: "order", id: idOf(sp.order), submitted: false };
}

export function walletHref(seller: string, cursor = ""): string {
  const q = new URLSearchParams({ seller });
  if (cursor) q.set("cursor", cursor);
  return `${WALLETS_PATH}?${q}`;
}

const cursorOf = (v: string | string[] | undefined) => {
  const cursor = first(v);
  return cursor.length <= MAX_CURSOR ? cursor : "";
};

export function debtsHref(cursor = ""): string {
  return cursor
    ? `${DEBTS_PATH}?${new URLSearchParams({ cursor })}`
    : DEBTS_PATH;
}

export function parseDebtParams(sp: Raw): { cursor: string } {
  return { cursor: cursorOf(sp.cursor) };
}

export interface AdjustmentParams {
  seller: string;
  cursor: string;
  items: string;
}

export function adjustmentsHref({ seller, cursor, items }: AdjustmentParams) {
  const q = new URLSearchParams();
  if (seller) q.set("seller", seller);
  if (cursor) q.set("cursor", cursor);
  if (items) q.set("items", items);
  return q.size ? `${ADJUSTMENTS_PATH}?${q}` : ADJUSTMENTS_PATH;
}

export function parseAdjustmentParams(sp: Raw): AdjustmentParams {
  return {
    seller: idOf(sp.seller),
    cursor: cursorOf(sp.cursor),
    items: cursorOf(sp.items),
  };
}

export function parseWalletParams(sp: Raw): {
  seller: string;
  cursor: string;
} {
  return { seller: idOf(sp.seller), cursor: cursorOf(sp.cursor) };
}

export const REFUND_BEARERS = ["seller", "agora"] as const;

export type RefundBearer = (typeof REFUND_BEARERS)[number];

export function isRefundBearer(value: unknown): value is RefundBearer {
  return (REFUND_BEARERS as readonly unknown[]).includes(value);
}

export function isRefundId(id: string): boolean {
  return REFUND_ID.test(id);
}

export function refundReasonError(reason: string): string | null {
  const length = [...reason.trim()].length;
  if (length === 0) return "Vui lòng nhập lý do hoàn tiền.";
  return length > REFUND_REASON_MAX
    ? `Lý do hoàn tiền tối đa ${REFUND_REASON_MAX} ký tự.`
    : null;
}

export function isRefundPart(amount: number): boolean {
  return Number.isSafeInteger(amount) && amount >= 0;
}
