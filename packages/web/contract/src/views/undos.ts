import {
  CancelReason,
  type OrderUndo,
  ReturnKind,
  ReturnReason,
  ReturnRejectReason,
  UndoAction,
  UndoActor,
  UndoBearer,
  UndoChannel,
  UndoKind,
  UndoStage,
  UndoStockState,
} from "../generated/platform/order/v1/order_pb";
import {
  PaymentMethod,
  UndoBookingState,
  UndoRefusal,
} from "../generated/platform/payment/v1/payment_pb";
import { fill } from "./fill";
import { DEFAULT_LANGUAGE, type Language, labelOf } from "./labels";
import type { Labels } from "./labels/types";
import { formatMoney, formatParts, formatXu } from "./money";
import { isoTs } from "./orders";
import { deadlinePhrase, destinationText, phrase } from "./phrases";

export type UndoReader = "buyer" | "seller" | "staff";

export interface ViewUndoLine {
  orderItemId: string;
  title: string;
  variantName: string;
  quantity: number;
  goodsValue: number;
  restock: number | null;
}

export interface ViewUndo {
  key: string;
  undoId: string;
  returnId: string;
  orderId: string;
  kind: UndoKind;
  stage: UndoStage;
  channel: UndoChannel;
  borneBy: UndoBearer;
  actor: UndoActor;
  openedAt: string;
  stageAt: string;
  deadlineAt: string;
  asked: number;
  money: number;
  xu: number;
  estimated: boolean;
  partsUnknown: boolean;
  xuReturned: boolean;
  paidByHand: boolean;
  cancelReason: CancelReason;
  returnReason: ReturnReason;
  rejectReason: ReturnRejectReason;
  returnNote: string;
  staffNote: string;
  platformVoucher: number;
  sellerNet: number;
  bookingState: UndoBookingState;
  refusal: UndoRefusal;
  actions: UndoAction[];
  returnKind: ReturnKind;
  lines: ViewUndoLine[];
  stockState: UndoStockState;
  shipping: number;
  cashReported: boolean;
  awarded: number;
  disputeId: string;
  disputeOpenedAt: string;
  disputeUnconfirmed: boolean;
  orderMoneyHeld: boolean;
}

export function mapUndo(u: OrderUndo): ViewUndo {
  return {
    key: u.undoId || u.returnId,
    undoId: u.undoId,
    returnId: u.returnId,
    orderId: u.orderId,
    kind: u.kind,
    stage: u.stage,
    channel: u.channel,
    borneBy: u.borneBy,
    actor: u.actor,
    openedAt: isoTs(u.openedAt),
    stageAt: isoTs(u.stageAt),
    deadlineAt: isoTs(u.deadlineAt),
    asked: Number(u.askedValue),
    money: Number(u.money),
    xu: Number(u.xu),
    estimated: u.estimated,
    partsUnknown: u.partsUnknown,
    xuReturned: u.xuReturned,
    paidByHand: u.paidByHand,
    cancelReason: u.cancelReason,
    returnReason: u.returnReason,
    rejectReason: u.rejectReason,
    returnNote: u.returnNote,
    staffNote: u.staffNote,
    platformVoucher: Number(u.platformVoucher),
    sellerNet: Number(u.sellerNet),
    bookingState: u.bookingState,
    refusal: u.refusal,
    actions: u.allowedActions,
    returnKind: u.returnKind,
    lines: u.lines.map((line) => ({
      orderItemId: line.orderItemId,
      title: line.title,
      variantName: line.variantName,
      quantity: line.quantity,
      goodsValue: Number(line.goodsValue),
      restock: line.restockQuantity ?? null,
    })),
    stockState: u.stockState,
    shipping: Number(u.shippingValue),
    cashReported: u.cashReported,
    awarded: Number(u.awardedValue),
    disputeId: u.disputeId,
    disputeOpenedAt: isoTs(u.disputeOpenedAt),
    disputeUnconfirmed: u.disputeUnconfirmed,
    orderMoneyHeld: u.orderMoneyHeld,
  };
}

const SENTENCES = {
  buyer: "undoStageBuyer",
  seller: "undoStageSeller",
  staff: "undoStageStaff",
} as const;

export function isKnownStage(stage: UndoStage): boolean {
  return stage !== UndoStage.UNSPECIFIED && UndoStage[stage] !== undefined;
}

const STAFF_BADGES: Partial<Record<UndoStage, keyof Labels["undoQueue"]>> = {
  [UndoStage.REFUND_BOOKING]: "NOT_BOOKED",
  [UndoStage.MONEY_STUCK]: "STUCK",
  [UndoStage.REFUND_REFUSED]: "REFUSED",
};

export function undoBadge(
  stage: UndoStage,
  language: Language = DEFAULT_LANGUAGE,
  reader: UndoReader = "buyer",
): string {
  const queue = reader === "staff" ? STAFF_BADGES[stage] : undefined;
  return queue
    ? labelOf("undoQueue", queue, language)
    : labelOf("undoStage", UndoStage[stage], language);
}

export function chargeText(
  channel: UndoChannel,
  method: PaymentMethod,
  language: Language = DEFAULT_LANGUAGE,
): string {
  const maybePaid =
    channel === UndoChannel.NONE &&
    method !== PaymentMethod.COD &&
    method !== PaymentMethod.NOT_NEEDED;
  return phrase(maybePaid ? "CHARGE_MAYBE_PAID" : "CHARGE_NOT_TAKEN", language);
}

export function undoTitle(
  u: ViewUndo,
  language: Language = DEFAULT_LANGUAGE,
): string {
  return u.kind === UndoKind.RETURN
    ? labelOf("returnKind", ReturnKind[u.returnKind], language)
    : labelOf("undoKind", UndoKind[u.kind], language);
}

export function lineText(
  line: ViewUndoLine,
  language: Language = DEFAULT_LANGUAGE,
): string {
  if (!line.title) {
    return phrase("UNITS", language, { units: String(line.quantity) });
  }
  const variant = line.variantName ? ` (${line.variantName})` : "";
  return `${line.title}${variant} × ${line.quantity}`;
}

const NO_MONEY_STAGES: Record<
  UndoReader,
  Partial<Record<UndoStage, keyof Labels["noMoney"]>>
> = {
  buyer: {
    [UndoStage.REFUND_SCHEDULED]: "BUYER_REFUND_SCHEDULED",
    [UndoStage.REFUND_BOOKING]: "BUYER_REFUND_BOOKING",
  },
  seller: { [UndoStage.REFUND_BOOKING]: "SELLER_REFUND_BOOKING" },
  staff: { [UndoStage.REFUND_BOOKING]: "STAFF_REFUND_BOOKING" },
};

const givesNothing = (u: ViewUndo) =>
  u.kind === UndoKind.RETURN && !u.partsUnknown && u.money + u.xu === 0;

const AMOUNTLESS_DISPUTE = {
  buyer: "BUYER_IN_DISPUTE",
  seller: "SELLER_IN_DISPUTE",
  staff: "STAFF_IN_DISPUTE",
} as const;

const refusalText = (u: ViewUndo, language: Language) =>
  labelOf("undoRefusal", UndoRefusal[u.refusal], language);

export function undoSentence(
  u: ViewUndo,
  reader: UndoReader,
  method: PaymentMethod,
  language: Language = DEFAULT_LANGUAGE,
): string {
  const destination = destinationText(PaymentMethod[method], language);
  const parts = formatParts(u.money, u.xu, language);
  const at = (name: keyof Labels["phrase"]) =>
    deadlinePhrase(name, u.deadlineAt, language);
  const nothing =
    u.stage === UndoStage.IN_DISPUTE && !u.undoId && u.asked === 0
      ? AMOUNTLESS_DISPUTE[reader]
      : givesNothing(u)
        ? NO_MONEY_STAGES[reader][u.stage]
        : undefined;
  const template = nothing
    ? labelOf("noMoney", nothing, language)
    : labelOf(SENTENCES[reader], UndoStage[u.stage], language);
  return fill(template, {
    money: formatMoney(u.money, language),
    disputed: formatMoney(u.undoId ? u.money : u.asked, language),
    xu: formatXu(u.xu, language),
    parts,
    total: formatMoney(u.money + u.xu, language),
    rejectReason: labelOf(
      "returnRejectReason",
      ReturnRejectReason[u.rejectReason],
      language,
    ),
    refusal: refusalText(u, language),
    destination,
    charge: chargeText(u.channel, method, language),
    arrival: u.paidByHand
      ? phrase("ARRIVAL_BY_HAND", language)
      : phrase("ARRIVAL_TO", language, { destination }),
    before: at("BEFORE"),
    at: u.deadlineAt ? at("AT") : phrase("AT_NONE", language),
    latest: at("LATEST"),
    disputeBefore: at("DISPUTE_BEFORE"),
    disputeFrom: at("DISPUTE_FROM"),
    objectBefore: at("OBJECT_BEFORE"),
    settlesAt: at("SETTLES_AT"),
    expected: u.partsUnknown ? "" : phrase("EXPECTED", language, { parts }),
  }).text;
}

const claimsUndo = (u: ViewUndo) =>
  u.kind === UndoKind.RETURN &&
  u.stage !== UndoStage.RETURN_REJECTED &&
  u.stage !== UndoStage.RETURN_CLOSED;

export const claimedWithoutGoods = (u: ViewUndo) =>
  claimsUndo(u) && u.returnKind === ReturnKind.REFUND_ONLY;

export function undoFacts(
  u: ViewUndo,
  reader: UndoReader,
  language: Language = DEFAULT_LANGUAGE,
): string[] {
  const decided = u.undoId !== "";
  const buyer = reader === "buyer";
  const staff = reader === "staff";
  const total = u.money + u.xu;
  const booking = (state: UndoBookingState, hiddenBy: UndoStage) =>
    staff && decided && u.bookingState === state && u.stage !== hiddenBy;
  const open =
    u.stage !== UndoStage.RETURN_REJECTED &&
    u.stage !== UndoStage.RETURN_CLOSED;
  const claim = claimsUndo(u);
  const nothing = claim && u.stage !== UndoStage.IN_DISPUTE && givesNothing(u);
  const withoutGoods = claimedWithoutGoods(u);
  const stock = (state: UndoStockState) => !buyer && u.stockState === state;
  const withFee =
    open &&
    u.shipping > 0 &&
    total >= u.shipping &&
    u.stage !== UndoStage.CANCELLED_NOT_COLLECTED;
  const facts: [keyof Labels["undoFact"], boolean][] = [
    ["SHIPPING", withFee && u.money >= u.shipping],
    ["SHIPPING_OF_TOTAL", withFee && u.money < u.shipping],
    [
      "XU_COMING",
      buyer &&
        u.xu > 0 &&
        !u.xuReturned &&
        ((u.stage >= UndoStage.REFUND_BOOKING &&
          u.stage <= UndoStage.UNDO_DONE) ||
          (u.stage === UndoStage.IN_DISPUTE && decided)),
    ],
    ["XU_RETURNED", buyer && u.xu > 0 && u.xuReturned],
    [
      "LESS_THAN_ASKED",
      decided && u.asked > total && !(u.awarded > 0 && total >= u.awarded),
    ],
    ["AWARDED_PART", u.awarded > 0 && u.awarded < u.asked],
    ["AWARDED", u.awarded > 0 && u.awarded >= u.asked],
    ["DISPUTE_CASH_REPORTED", u.cashReported],
    ["ORDER_MONEY_HELD", reader === "seller" && u.orderMoneyHeld],
    ["DISPUTE_UNCONFIRMED", staff && u.disputeUnconfirmed],
    ["LATE_MONEY", buyer && u.channel === UndoChannel.NONE && u.money > 0],
    [
      "BORNE_BY_AGORA",
      !buyer &&
        u.borneBy === UndoBearer.AGORA &&
        u.channel !== UndoChannel.NONE &&
        u.stage !== UndoStage.CANCELLED_NOT_COLLECTED &&
        u.stage !== UndoStage.CANCELLED_ALREADY_REFUNDED,
    ],
    ["WALLET", reader === "seller" && u.sellerNet < 0],
    ["WALLET_ADDED", reader === "seller" && u.sellerNet > 0],
    ["PARTS_UNKNOWN", u.partsUnknown],
    [
      "BOOKING_REFUSED",
      booking(UndoBookingState.REFUSED, UndoStage.REFUND_REFUSED),
    ],
    [
      "BOOKING_WAITING",
      booking(UndoBookingState.WAITING, UndoStage.REFUND_BOOKING),
    ],
    ["NOTHING_DUE", nothing && u.asked === 0],
    ["NOTHING_MORE", nothing && u.asked > 0 && !decided],
    ["WITHOUT_GOODS_BUYER", withoutGoods && buyer],
    ["WITHOUT_GOODS_SELLER", withoutGoods && reader === "seller"],
    ["WITHOUT_GOODS_STAFF", withoutGoods && staff],
    [
      "GOODS_BACK_ASKED",
      reader === "seller" && stock(UndoStockState.WAITING_SELLER),
    ],
    ["GOODS_BACK_AWAITED", staff && stock(UndoStockState.WAITING_SELLER)],
    ["STOCK_OWED", stock(UndoStockState.OWED)],
    ["STOCK_RETURNED", stock(UndoStockState.RETURNED)],
    ["STOCK_WRITTEN_OFF", stock(UndoStockState.WRITTEN_OFF)],
  ];
  const restocked = u.lines.reduce((sum, line) => sum + (line.restock ?? 0), 0);
  const values = {
    xu: formatXu(u.xu, language),
    asked: formatMoney(u.asked, language),
    awarded: formatMoney(u.awarded, language),
    money: formatMoney(u.money, language),
    total: formatMoney(total, language),
    amount: formatMoney(Math.abs(u.sellerNet), language),
    refusal: refusalText(u, language),
    shipping: formatMoney(u.shipping, language),
    units: String(restocked),
  };
  return facts
    .filter(([, shown]) => shown)
    .map(([name]) => fill(labelOf("undoFact", name, language), values).text);
}
