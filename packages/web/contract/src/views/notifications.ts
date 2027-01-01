import { formatDate } from "../date-time";
import { ModerationReason } from "../generated/platform/listing/v1/listing_pb";
import { ParcelReason } from "../generated/platform/logistics/v1/logistics_pb";
import {
  type Notification,
  type NotificationAudience,
  NotificationCode,
  type NotificationParams,
  type NotificationType,
} from "../generated/platform/notification/v1/notification_pb";
import {
  CancelReason,
  ReturnReason,
  ReturnRejectReason,
  UndoKind,
  UndoMoneyState,
} from "../generated/platform/order/v1/order_pb";
import {
  AdjustmentReason,
  PaymentMethod,
  PayoutFailure,
  PayoutRejectReason,
  SellerDebtCause,
  UnmatchedMoneyReason,
} from "../generated/platform/payment/v1/payment_pb";
import { buyerCancelText, sellerCancelText } from "./cancelReasons";
import { fill } from "./fill";
import { DEFAULT_LANGUAGE, type Language, labelOf } from "./labels";
import type { Labels } from "./labels/types";
import { formatMoney, formatParts, formatXu } from "./money";
import { isoTs } from "./orders";
import { SHIPPING_BRAND, parcelReasonText } from "./parcels";
import { deadlinePhrase, destinationText, phrase } from "./phrases";

export interface ViewNoticeParams {
  orderId?: string;
  listingId?: string;
  listingTitle?: string;
  senderName?: string;
  messageExcerpt?: string;
  senderErased?: boolean;
  amount?: string;
  previousAmount?: string;
  xu?: string;
  currency?: string;
  stock?: number;
  deadline?: string;
  moderationReason?: string;
  trackingCode?: string;
  parcelReason?: string;
  cancelReason?: string;
  undoKind?: string;
  returnReason?: string;
  rejectReason?: string;
  paymentMethod?: string;
  payoutFailure?: string;
  payoutRejectReason?: string;
  debtCause?: string;
  adjustmentReason?: string;
  unmatchedReason?: string;
  units?: number;
  orderMoneyHeld?: boolean;
  cashState?: string;
}

export interface ViewNotice {
  code?: string;
  params?: ViewNoticeParams;
}

export interface ViewNotification extends ViewNotice {
  id: string;
  type: NotificationType;
  audience: NotificationAudience;
  linkUrl: string;
  isRead: boolean;
  createdAt: string;
}

const named = (names: Record<number, string>, value: number | undefined) =>
  value === undefined ? undefined : (names[value] ?? "UNKNOWN");

function mapParams(p: NotificationParams): ViewNoticeParams {
  const values: ViewNoticeParams = {
    orderId: p.orderId,
    listingId: p.listingId,
    listingTitle: p.listingTitle,
    senderName: p.senderName,
    messageExcerpt: p.messageExcerpt,
    senderErased: p.senderErased,
    amount: p.amount?.toString(),
    previousAmount: p.previousAmount?.toString(),
    xu: p.xu?.toString(),
    currency: p.currency,
    stock: p.stock,
    deadline: p.deadline ? isoTs(p.deadline) : undefined,
    moderationReason: named(ModerationReason, p.moderationReason),
    trackingCode: p.trackingCode,
    parcelReason: named(ParcelReason, p.parcelReason),
    cancelReason: named(CancelReason, p.cancelReason),
    undoKind: named(UndoKind, p.undoKind),
    returnReason: named(ReturnReason, p.returnReason),
    rejectReason: named(ReturnRejectReason, p.rejectReason),
    paymentMethod: named(PaymentMethod, p.paymentMethod),
    payoutFailure: named(PayoutFailure, p.payoutFailure),
    payoutRejectReason: named(PayoutRejectReason, p.payoutRejectReason),
    debtCause: named(SellerDebtCause, p.debtCause),
    adjustmentReason: named(AdjustmentReason, p.adjustmentReason),
    unmatchedReason: named(UnmatchedMoneyReason, p.unmatchedReason),
    units: p.units,
    orderMoneyHeld: p.orderMoneyHeld,
    cashState: named(UndoMoneyState, p.cashState),
  };
  return Object.fromEntries(
    Object.entries(values).filter(([, value]) => value !== undefined),
  );
}

export function mapNotification(n: Notification): ViewNotification {
  return {
    id: n.id,
    type: n.type,
    audience: n.audience,
    linkUrl: n.linkUrl,
    isRead: n.isRead,
    createdAt: n.createdAt
      ? formatDate(Number(n.createdAt.seconds) * 1000)
      : "",
    code: NotificationCode[n.code] ?? "UNKNOWN",
    params: n.params ? mapParams(n.params) : undefined,
  };
}

const positive = (value: string | undefined) =>
  value !== undefined && BigInt(value) > 0n;

function cashPhrase(
  reader: "BUYER" | "SELLER",
  params: ViewNoticeParams,
  language: Language,
): string {
  const { cashState, amount, deadline } = params;
  if (amount === undefined) return "";
  const values = { amount: formatMoney(amount, language) };
  if (cashState === "SELLER_OWES")
    return phrase(`CASH_OWED_${reader}`, language, values);
  if (cashState === "CASH_CLOSED")
    return phrase(`CASH_CLOSED_${reader}`, language, values);
  if (cashState !== "SELLER_SAYS_PAID") return "";
  const said = phrase(`CASH_SAID_${reader}`, language, values);
  return reader === "BUYER"
    ? said + deadlinePhrase("CASH_DISPUTE_BEFORE", deadline, language)
    : said;
}

function valuesOf(
  code: string,
  params: ViewNoticeParams,
  language: Language,
): Record<string, string | undefined> {
  const number = new Intl.NumberFormat(language);
  const format = <T>(value: T | undefined, write: (value: T) => string) =>
    value === undefined ? undefined : write(value);
  const deadline = (name: keyof Labels["phrase"]) =>
    deadlinePhrase(name, params.deadline, language);
  const parts =
    positive(params.amount) || positive(params.xu)
      ? formatParts(params.amount ?? 0, params.xu ?? 0, language)
      : undefined;
  const { undoKind, returnReason } = params;
  const orderId = format(
    params.orderId || undefined,
    (value) => `#${value.slice(0, 8)}`,
  );
  const adjustmentReason = format(params.adjustmentReason, (value) =>
    labelOf("adjustmentReason", value, language),
  );
  const ofUnits = (name: keyof Labels["phrase"]) =>
    params.units
      ? phrase(name, language, { units: number.format(params.units) })
      : "";
  return {
    orderId,
    adjustmentReason,
    payoutFailure: format(params.payoutFailure, (value) =>
      labelOf("payoutFailure", value, language),
    ),
    payoutRejectReason: format(params.payoutRejectReason, (value) =>
      labelOf("payoutRejectReason", value, language),
    ),
    debtCause: format(params.debtCause, (value) =>
      labelOf("sellerDebtCause", value, language),
    ),
    unmatchedReason: format(params.unmatchedReason, (value) =>
      labelOf("unmatchedMoneyReasonBuyer", value, language),
    ),
    ofOrder: orderId ? phrase("OF_ORDER", language, { orderId }) : "",
    correctionNote: adjustmentReason
      ? phrase("CORRECTION_NOTE", language, { adjustmentReason })
      : "",
    listingTitle: params.listingTitle,
    senderName: params.senderName || undefined,
    messageExcerpt: params.messageExcerpt,
    amount: format(params.amount, (value) => formatMoney(value, language)),
    previousAmount: format(params.previousAmount, (value) =>
      formatMoney(value, language),
    ),
    xu: format(params.xu, (value) => formatXu(value, language)),
    parts,
    stock: format(params.stock, (value) => number.format(value)),
    reason: format(params.moderationReason, (value) =>
      labelOf("moderationReason", value, language),
    ),
    trackingCode: params.trackingCode,
    parcelReason: format(params.parcelReason, (value) =>
      parcelReasonText(
        ParcelReason[value as keyof typeof ParcelReason] ??
          ParcelReason.UNSPECIFIED,
        language,
      ),
    ),
    cancelReason: format(params.cancelReason, (value) =>
      (code.endsWith("_SELLER") ? sellerCancelText : buyerCancelText)(
        CancelReason[value as keyof typeof CancelReason] ??
          CancelReason.UNSPECIFIED,
        language,
      ),
    ),
    rejectReason: format(params.rejectReason, (value) =>
      labelOf("returnRejectReason", value, language),
    ),
    destination: format(params.paymentMethod, (value) =>
      destinationText(value, language),
    ),
    undoReason:
      undoKind === undefined || returnReason === undefined
        ? undefined
        : undoKind === "GOODWILL"
          ? labelOf("undoKind", undoKind, language).toLocaleLowerCase(language)
          : labelOf("returnReason", returnReason, language),
    shipBy: deadline("SHIP_BY"),
    before: deadline("BEFORE"),
    latest: deadline("LATEST"),
    disputeBefore: deadline("DISPUTE_BEFORE"),
    disputeFrom: deadline("DISPUTE_FROM"),
    objectBefore: deadline("OBJECT_BEFORE"),
    returnUntil: deadline("RETURN_UNTIL"),
    refundBack: parts ? phrase("REFUND_BACK", language, { parts }) : "",
    xuBack: positive(params.xu)
      ? phrase("XU_BACK", language, {
          xu: formatXu(params.xu as string, language),
        })
      : "",
    ofAmount: positive(params.amount)
      ? phrase("OF_AMOUNT", language, {
          amount: formatMoney(params.amount as string, language),
        })
      : "",
    orderMoneyHeld: params.orderMoneyHeld
      ? phrase("ORDER_MONEY_HELD", language)
      : "",
    cashForBuyer: cashPhrase("BUYER", params, language),
    cashForSeller: cashPhrase("SELLER", params, language),
    notCharged: phrase("CHARGE_NOT_TAKEN", language),
    maybeCharged: phrase("CHARGE_MAYBE_PAID", language),
    brand: SHIPPING_BRAND[language],
    ofUnits: ofUnits("OF_UNITS"),
    goodsBack: ofUnits("GOODS_BACK"),
  };
}

function noMoneyNotice(
  code: string,
  { amount, xu }: ViewNoticeParams,
): keyof Labels["noMoney"] | undefined {
  if (code === "DISPUTE_OPENED_SELLER") {
    return amount === undefined ? code : undefined;
  }
  if (positive(amount) || positive(xu)) return undefined;
  if (code === "RETURN_REQUESTED_SELLER") {
    return amount === undefined ? undefined : code;
  }
  return code === "REFUND_SCHEDULED_SELLER" || code === "REFUND_DECIDED_SELLER"
    ? code
    : undefined;
}

export function noticeText(
  notice: ViewNotice,
  language: Language = DEFAULT_LANGUAGE,
): { title: string; body: string } {
  const { code = "UNSPECIFIED", params = {} } = notice;
  if (code === "UNSPECIFIED") {
    return {
      title: labelOf("notificationTitle", undefined, language),
      body: labelOf("notificationBody", undefined, language),
    };
  }

  const values = valuesOf(code, params, language);
  const write = (set: "notificationTitle" | "notificationBody") => {
    const nothing =
      set === "notificationBody" ? noMoneyNotice(code, params) : undefined;
    const template = nothing
      ? labelOf("noMoney", nothing, language)
      : labelOf(set, code, language);
    const { text, missing } = fill(template, values);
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
