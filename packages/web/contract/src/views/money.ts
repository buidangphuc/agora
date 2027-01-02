import { fill } from "./fill";
import { DEFAULT_LANGUAGE, type Language, labelOf } from "./labels";

export type Amount = number | bigint | string;

const grouped = (value: Amount, language: Language) => {
  if (value === undefined || value === null) return "";
  if (typeof value === "number" && !Number.isFinite(value)) return "";
  return new Intl.NumberFormat(language).format(
    typeof value === "number" ? Math.round(value) : BigInt(value),
  );
};

const withUnit = (number: string, unit: string) =>
  number === "" ? "" : `${number}${unit}`;

/** Money in dong in its one written form, for example 100.000đ. */
export function formatMoney(
  value: Amount,
  language: Language = DEFAULT_LANGUAGE,
): string {
  return withUnit(grouped(value, language), "đ");
}

/** An amount of xu in its one written form, for example 100.000 xu. */
export function formatXu(
  value: Amount,
  language: Language = DEFAULT_LANGUAGE,
): string {
  return withUnit(grouped(value, language), " xu");
}

export function formatParts(
  money: Amount,
  xu: Amount,
  language: Language = DEFAULT_LANGUAGE,
): string {
  if (BigInt(xu) === 0n) return formatMoney(money, language);
  if (BigInt(money) === 0n) return formatXu(xu, language);
  return fill(labelOf("phrase", "PARTS_BOTH", language), {
    money: formatMoney(money, language),
    xu: formatXu(xu, language),
  }).text;
}
