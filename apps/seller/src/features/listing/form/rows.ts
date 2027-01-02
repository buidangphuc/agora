import {
  FIELD_MESSAGES,
  MAX_STOCK,
  NEGATIVE_RESULT_MESSAGE,
  STOCK_OVER_MESSAGE,
} from "../domain/validation";
import type { FormVariant } from "./types";

export interface VariantRow {
  key: string;
  value: FormVariant;
  /** The seller picked an option once, so the row is sent and checked. */
  picked?: boolean;
}

export function isSent({ value, picked }: VariantRow): boolean {
  return Boolean(value.id || picked || value.options?.length);
}

export function holdsInput({ value }: VariantRow): boolean {
  return (
    Boolean(value.sku?.trim()) ||
    value.price !== undefined ||
    value.stock !== undefined
  );
}

export function toNumber(value: string): number {
  return value.trim() === "" ? Number.NaN : Number(value);
}

export function toDelta(value: string): number {
  return value.trim() === "" ? 0 : Number(value);
}

export function deltaError(stock: number, delta: number): string | undefined {
  if (!Number.isInteger(delta)) return FIELD_MESSAGES.stockDelta;
  if (stock + delta < 0) return NEGATIVE_RESULT_MESSAGE;
  if (stock + delta > MAX_STOCK) return STOCK_OVER_MESSAGE;
  return undefined;
}
