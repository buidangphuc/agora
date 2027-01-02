import type { Language } from "./labels";

export type Reader = "buyer" | "seller" | "admin" | "shipping";

export function refusalText(
  _err: unknown,
  _reader: Reader,
  _language?: Language,
): string | undefined {
  return undefined;
}

export function errorText(
  _err: unknown,
  _reader: Reader,
  _language?: Language,
): string {
  return "";
}
