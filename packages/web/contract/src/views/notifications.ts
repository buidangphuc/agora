import { DEFAULT_LANGUAGE, type Language, labelOf } from "./labels";

export interface ViewNoticeParams {
  listingId?: string;
  listingTitle?: string;
  senderName?: string;
  messageExcerpt?: string;
  senderErased?: boolean;
  amount?: string;
  previousAmount?: string;
  xu?: string;
  stock?: number;
  moderationReason?: string;
}

export interface ViewNotice {
  title: string;
  body: string;
  code?: string;
  params?: ViewNoticeParams;
}

const PLACEHOLDER = /\{(\w+)\}/g;

function valuesOf(
  params: ViewNoticeParams,
  language: Language,
): Record<string, string | undefined> {
  const number = new Intl.NumberFormat(language);
  const format = <T>(value: T | undefined, write: (value: T) => string) =>
    value === undefined ? undefined : write(value);
  const price = (value: string) => `₫${number.format(BigInt(value))}`;
  return {
    listingTitle: params.listingTitle,
    senderName: params.senderName || undefined,
    messageExcerpt: params.messageExcerpt,
    amount: format(params.amount, price),
    previousAmount: format(params.previousAmount, price),
    xu: format(params.xu, (value) => `${number.format(BigInt(value))} xu`),
    stock: format(params.stock, (value) => number.format(value)),
    reason: format(params.moderationReason, (value) =>
      labelOf("moderationReason", value, language),
    ),
  };
}

export function noticeText(
  notice: ViewNotice,
  language: Language = DEFAULT_LANGUAGE,
): { title: string; body: string } {
  const { code = "UNSPECIFIED", params = {} } = notice;
  if (code === "UNSPECIFIED") {
    return { title: notice.title, body: notice.body };
  }

  const values = valuesOf(params, language);
  const write = (set: "notificationTitle" | "notificationBody") => {
    let missing = false;
    const text = labelOf(set, code, language).replace(
      PLACEHOLDER,
      (_, name: string) => {
        const value = values[name];
        missing ||= value === undefined;
        return value ?? "";
      },
    );
    return missing ? labelOf(set, undefined, language) : text;
  };

  if (code === "CHAT_MESSAGE_RECIPIENT") {
    const unnamed = labelOf("chatNotice", "UNNAMED", language);
    if (params.senderErased) {
      return {
        title: unnamed,
        body: labelOf("chatNotice", "ERASED", language),
      };
    }
    return {
      title: values.senderName ? write("notificationTitle") : unnamed,
      body: write("notificationBody"),
    };
  }

  return {
    title: write("notificationTitle"),
    body: write("notificationBody"),
  };
}
