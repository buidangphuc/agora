import { fill } from "./fill";
import { DEFAULT_LANGUAGE, type Language, labelOf } from "./labels";

export type Amount = number | bigint | string;

const grouped = (value: Amount, language: Language) =>
  new Intl.NumberFormat(language).format(BigInt(value));

export function formatMoney(
  value: Amount,
  language: Language = DEFAULT_LANGUAGE,
): string {
  return `${grouped(value, language)}đ`;
}

export function formatXu(
  value: Amount,
  language: Language = DEFAULT_LANGUAGE,
): string {
  return `${grouped(value, language)} xu`;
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
