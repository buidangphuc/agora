import {
  ReturnKind,
  type ReturnReason,
  ReturnStatus,
  UndoChannel,
} from "../generated/platform/order/v1/order_pb";
import { fill } from "./fill";
import { DEFAULT_LANGUAGE, type Language, labelOf } from "./labels";
import type { Labels } from "./labels/types";
import { formatMoney, formatParts } from "./money";

type ClaimKind = Exclude<keyof typeof ReturnKind, "UNSPECIFIED">;

export const RETURN_ASKS: Record<
  ClaimKind,
  readonly (keyof typeof ReturnReason)[]
> = {
  GOODS: ["CHANGED_MIND", "DEFECTIVE", "WRONG_ITEM", "DAMAGED", "OTHER"],
  REFUND_ONLY: ["NOT_RECEIVED", "DAMAGED", "DEFECTIVE", "WRONG_ITEM", "OTHER"],
};

export interface QuotedClaim {
  kind: ReturnKind;
  reason: ReturnReason;
  channel: UndoChannel;
  asked: number;
  goods: number;
  shipping: number;
  shippingLeft: number;
  money: number;
  xu: number;
}

export function alreadyAnswered(status: ReturnStatus): boolean {
  return status !== ReturnStatus.PENDING;
}

export function quoteLines(
  q: QuotedClaim,
  language: Language = DEFAULT_LANGUAGE,
): string[] {
  const goods = q.kind === ReturnKind.GOODS;
  const back = q.money + q.xu > 0;
  const lines: [keyof Labels["quoteLine"], boolean][] = [
    ["PARTS", back],
    ["SHIPPING", q.shipping > 0],
    ["NO_SHIPPING", goods && q.shipping === 0 && q.shippingLeft > 0],
    ["CASH", q.channel === UndoChannel.SELLER_CASH && q.money > 0],
    ["LESS", goods && back && q.asked > q.goods + q.shipping],
    ["NOTHING", goods && !back],
  ];
  const values = {
    parts: formatParts(q.money, q.xu, language),
    money: formatMoney(q.money, language),
    shipping: formatMoney(q.shipping, language),
  };
  return lines
    .filter(([, shown]) => shown)
    .map(([name]) => fill(labelOf("quoteLine", name, language), values).text);
}

export type AmountAsk = {
  field: boolean;
  ok: boolean;
  help: string;
  error: string;
};

const WHOLE = /^\d+$/;

export function amountAsk(
  typed: string,
  limit: number | null,
  language: Language = DEFAULT_LANGUAGE,
): AmountAsk {
  const say = (name: keyof Labels["returnAmount"]) =>
    fill(labelOf("returnAmount", name, language), {
      limit: limit === null ? "" : formatMoney(limit, language),
    }).text;
  if (limit === 0) {
    return { field: false, ok: false, help: say("NOTHING_LEFT"), error: "" };
  }
  const value = typed.trim();
  const problem = (): keyof Labels["returnAmount"] | undefined => {
    if (!value) return "EMPTY";
    if (!WHOLE.test(value) || Number(value) === 0) return "INVALID";
    if (limit !== null && Number(value) > limit) return "ABOVE";
    return undefined;
  };
  const found = problem();
  return {
    field: true,
    ok: limit !== null && found === undefined,
    help: limit === null ? "" : say("MAX"),
    error: found ? say(found) : "",
  };
}

export function kindNote(
  kind: ClaimKind,
  goodsBlocked: boolean,
  language: Language = DEFAULT_LANGUAGE,
): string[] {
  const notes: [keyof Labels["returnKindNote"], boolean][] = [
    ["GOODS_BLOCKED", goodsBlocked],
    ["REFUND_ONLY", kind === "REFUND_ONLY" && !goodsBlocked],
    ["REFUND_ONLY_BLOCKED", kind === "REFUND_ONLY" && goodsBlocked],
  ];
  return notes
    .filter(([, shown]) => shown)
    .map(([name]) => labelOf("returnKindNote", name, language));
}
