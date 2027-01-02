import { ConnectError } from "@connectrpc/connect";

import { GENERIC_ERROR_MESSAGE } from "../action-result";
import { formatDateTime, formatNumericDate } from "../date-time";
import { ErrorInfo } from "../errors";
import { DEFAULT_LANGUAGE, type Language, labelOf } from "./labels";
import type { RefusalText, RefusalWords } from "./labels/refusals";
import { refusalsEn } from "./labels/refusals.en";
import { refusalsVi } from "./labels/refusals.vi";
import { formatMoney } from "./money";

export type Reader = "buyer" | "seller" | "admin" | "shipping";

const TABLES = { vi: refusalsVi, en: refusalsEn };

const PLACEHOLDER = /\{(\w+)(?::(\w+))?\}/g;

const SECONDS_PER_DAY = 86400;
const BYTES_PER_MB = 1024 * 1024;
const VOUCHER_PREFIX = "VOUCHER_REFUSAL_";

function number(raw: string): number | undefined {
  const value = Number(raw);
  return raw.trim() !== "" && Number.isFinite(value) ? value : undefined;
}

function instant(raw: string, format: (at: Date) => string) {
  const at = new Date(raw);
  return Number.isNaN(at.getTime()) ? undefined : format(at);
}

function formatted(
  raw: string,
  kind: string | undefined,
  language: Language,
): string | undefined {
  if (kind === "text") return raw || undefined;
  if (kind === "time") return instant(raw, formatDateTime);
  if (kind === "date") return instant(raw, formatNumericDate);
  if (kind === "voucher") {
    return raw.startsWith(VOUCHER_PREFIX)
      ? labelOf("voucherRefusal", raw.slice(VOUCHER_PREFIX.length), language)
      : undefined;
  }
  const value = number(raw);
  if (value === undefined) return undefined;
  const grouped = new Intl.NumberFormat(language, { maximumFractionDigits: 2 });
  if (kind === "money") return formatMoney(value, language);
  if (kind === "mb") return `${grouped.format(value / BYTES_PER_MB)} MB`;
  if (kind === "days") {
    const days = value / SECONDS_PER_DAY;
    return Number.isInteger(days) ? grouped.format(days) : undefined;
  }
  return grouped.format(value);
}

function filled(
  text: RefusalText,
  metadata: Record<string, string>,
  language: Language,
): string | undefined {
  for (const item of Array.isArray(text) ? text : [text]) {
    let template = item;
    if (typeof template !== "string") {
      const [key, expected] = template.when;
      if (metadata[key] !== expected) continue;
      template = template.text;
    }
    let missing = false;
    const out = template.replace(PLACEHOLDER, (_, name, kind) => {
      const value = Object.hasOwn(metadata, name)
        ? formatted(metadata[name], kind, language)
        : undefined;
      missing ||= value === undefined;
      return value ?? "";
    });
    if (!missing) return out;
  }
  return undefined;
}

function textFor(words: RefusalWords, reader: Reader) {
  if (typeof words === "string" || Array.isArray(words)) return words;
  return words[reader] ?? words.all;
}

export function refusalTexts(
  err: unknown,
  reader: Reader,
  language: Language = DEFAULT_LANGUAGE,
): string[] {
  if (!(err instanceof ConnectError)) return [];
  const table = TABLES[language];
  return err.findDetails(ErrorInfo).flatMap((info) => {
    const key = `${info.domain}/${info.reason}`;
    if (!Object.hasOwn(table, key)) return [];
    const text = textFor(table[key], reader);
    return (text && filled(text, info.metadata ?? {}, language)) || [];
  });
}

export function refusalText(
  err: unknown,
  reader: Reader,
  language: Language = DEFAULT_LANGUAGE,
): string | undefined {
  return refusalTexts(err, reader, language)[0];
}

export function errorText(
  err: unknown,
  reader: Reader,
  language: Language = DEFAULT_LANGUAGE,
): string {
  return refusalText(err, reader, language) ?? GENERIC_ERROR_MESSAGE;
}

export function reasonText(
  key: string,
  reader: Reader,
  metadata: Record<string, string> = {},
  language: Language = DEFAULT_LANGUAGE,
): string {
  const words = Object.hasOwn(TABLES[language], key)
    ? textFor(TABLES[language][key], reader)
    : undefined;
  return (words && filled(words, metadata, language)) || GENERIC_ERROR_MESSAGE;
}
