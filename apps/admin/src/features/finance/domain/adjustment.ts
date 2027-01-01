import {
  AdjustmentReason,
  ReconciliationRule,
  SellerDebtCause,
  type WalletTransactionType,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { labelOf } from "@fe-platform/contract/views/labels";

import { bookingIdError } from "@/domain/moneyIds";
import type { ReconciliationItemRef } from "@/lib/gateway/adjustments";

export type AdjustmentTarget = { balance: number | null } & (
  | {
      kind: "line";
      sellerId: string;
      batchId: string;
      orderId: string;
      type: WalletTransactionType;
      amount: number;
      batchAmount: number;
    }
  | {
      kind: "item";
      sellerId: string;
      item: ReconciliationItemRef;
      orderId: string;
      proposedAmount: number;
    }
  | { kind: "repaid"; sellerId: string; debt: number }
  | { kind: "written_off"; sellerId: string; debt: number }
);

export type Direction = "add" | "take" | "";

export const MAX_FURTHER_ITEMS = 20;
export const FURTHER_RULES: readonly ReconciliationRule[] = [
  ReconciliationRule.SETTLEMENT_ENTRY,
  ReconciliationRule.COD_SHARE,
  ReconciliationRule.UNDO_BATCH,
];
const ITEM_RULES: readonly ReconciliationRule[] = [
  ...FURTHER_RULES,
  ReconciliationRule.ORDER_ZERO,
  ReconciliationRule.PAYOUT_ENTRY,
];
const KEY = /^[A-Za-z0-9._:-]{1,64}$/;

export const sameItem = (a: ReconciliationItemRef, b: ReconciliationItemRef) =>
  a.rule === b.rule && a.subjectId === b.subjectId;

export function hasFurtherItems(target: AdjustmentTarget): boolean {
  if (target.kind === "line") return target.orderId !== "";
  return (
    target.kind === "item" &&
    target.orderId !== "" &&
    target.item.rule !== ReconciliationRule.PAYOUT_ENTRY
  );
}

export function reasonOf(target: AdjustmentTarget): AdjustmentReason {
  if (target.kind === "repaid") return AdjustmentReason.DEBT_REPAID;
  if (target.kind === "written_off") return AdjustmentReason.DEBT_WRITTEN_OFF;
  return AdjustmentReason.WRONG_BOOKING;
}

export function amountOf(text: string): number | null {
  const typed = text.trim();
  if (!/^\d+$/.test(typed)) return null;
  const amount = Number(typed);
  return Number.isSafeInteger(amount) && amount > 0 ? amount : null;
}

export function defaultsOf(target: AdjustmentTarget): {
  direction: Direction;
  amount: string;
} {
  if (target.kind === "repaid" || target.kind === "written_off") {
    return {
      direction: "add",
      amount: target.debt > 0 ? String(target.debt) : "",
    };
  }
  const signed =
    target.kind === "line" ? -target.batchAmount : target.proposedAmount;
  if (signed === 0) return { direction: "", amount: "" };
  return {
    direction: signed > 0 ? "add" : "take",
    amount: String(Math.abs(signed)),
  };
}

export function correctedText(row: {
  reason: AdjustmentReason;
  batchId: string;
  item: ReconciliationItemRef | null;
}): string {
  if (row.batchId) return row.batchId;
  if (row.item) return itemText(row.item);
  if (row.reason === AdjustmentReason.DEBT_REPAID) {
    return "Chuyển khoản của người bán";
  }
  return row.reason === AdjustmentReason.DEBT_WRITTEN_OFF ? "Khoản nợ" : "—";
}

export const ruleText = (rule: ReconciliationRule) =>
  labelOf("reconciliationRule", ReconciliationRule[rule]);

export const itemText = (item: ReconciliationItemRef) =>
  `${ruleText(item.rule)} ${item.subjectId}`;

export const reasonText = (reason: AdjustmentReason) =>
  labelOf("adjustmentReason", AdjustmentReason[reason]);

export const debtCauseText = (cause: SellerDebtCause) =>
  labelOf("sellerDebtCause", SellerDebtCause[cause]);

const isId = (value: unknown) =>
  typeof value === "string" && bookingIdError(value) === null;

const isItem = (value: unknown, rules: readonly ReconciliationRule[]) => {
  const item = value as ReconciliationItemRef | undefined;
  return !!item && rules.includes(item.rule) && isId(item.subjectId);
};

export function isValidAdjustment(value: unknown, orderId: unknown): boolean {
  if (typeof value !== "object" || value === null) return false;
  const input = value as Record<string, unknown>;
  const { key, sellerId, amount, reason, expectedBalance, batchId, item } =
    input;
  const further = input.alsoSettles ?? [];
  if (typeof key !== "string" || !KEY.test(key)) return false;
  if (typeof sellerId !== "string" || !sellerId || sellerId.length > 128) {
    return false;
  }
  if (!Number.isSafeInteger(amount) || amount === 0) return false;
  if (!Number.isSafeInteger(expectedBalance)) return false;
  if (batchId !== undefined && !isId(batchId)) return false;
  if (item !== undefined && !isItem(item, ITEM_RULES)) return false;
  if (!Array.isArray(further) || typeof orderId !== "string") return false;

  if (
    reason === AdjustmentReason.DEBT_REPAID ||
    reason === AdjustmentReason.DEBT_WRITTEN_OFF
  ) {
    return (
      batchId === undefined &&
      item === undefined &&
      further.length === 0 &&
      (amount as number) > 0
    );
  }
  if (reason !== AdjustmentReason.WRONG_BOOKING) return false;
  if ((batchId === undefined) === (item === undefined)) return false;
  if (further.length === 0) return true;

  const target = item as ReconciliationItemRef | undefined;
  return (
    orderId !== "" &&
    target?.rule !== ReconciliationRule.PAYOUT_ENTRY &&
    further.length <= MAX_FURTHER_ITEMS &&
    further.every(
      (other, i) =>
        isItem(other, FURTHER_RULES) &&
        !(target && sameItem(other, target)) &&
        further.findIndex((first) => sameItem(first, other)) === i,
    )
  );
}
