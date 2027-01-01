import {
  CancelReason,
  type OrderUndo,
  ReturnReason,
  ReturnRejectReason,
  UndoAction,
  UndoActor,
  UndoBearer,
  UndoChannel,
  UndoKind,
  UndoStage,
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

export function undoBadge(
  stage: UndoStage,
  language: Language = DEFAULT_LANGUAGE,
): string {
  return labelOf("undoStage", UndoStage[stage], language);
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
  return fill(labelOf(SENTENCES[reader], UndoStage[u.stage], language), {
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
    expected: u.partsUnknown ? "" : phrase("EXPECTED", language, { parts }),
  }).text;
}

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
  const facts: [keyof Labels["undoFact"], boolean][] = [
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
  ];
  const values = {
    xu: formatXu(u.xu, language),
    asked: formatMoney(u.asked, language),
    awarded: formatMoney(u.awarded, language),
    money: formatMoney(u.money, language),
    total: formatMoney(total, language),
    amount: formatMoney(Math.abs(u.sellerNet), language),
    refusal: refusalText(u, language),
  };
  return facts
    .filter(([, shown]) => shown)
    .map(([name]) => fill(labelOf("undoFact", name, language), values).text);
}
