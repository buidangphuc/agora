import { Timestamp } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";

import { Dispute } from "../generated/platform/engagement/v1/engagement_pb";
import {
  OrderUndo,
  UndoChannel,
  UndoKind,
  UndoStage,
} from "../generated/platform/order/v1/order_pb";
import { PaymentMethod } from "../generated/platform/payment/v1/payment_pb";
import { mapDispute } from "./disputes";
import { type ViewNoticeParams, noticeText } from "./notifications";
import {
  type UndoReader,
  type ViewUndo,
  mapUndo,
  undoFacts,
  undoSentence,
} from "./undos";

const READERS: UndoReader[] = ["buyer", "seller", "staff"];
const ARRIVAL =
  /đã về|đã hoàn xong|\barrived\b|\breached\b|refunded .*in full/i;
const DEADLINE = "2026-11-02T17:00:00.000Z";

const undo = (over: Partial<ViewUndo> = {}): ViewUndo => ({
  ...mapUndo(new OrderUndo()),
  key: "u1",
  undoId: "u1",
  returnId: "r1",
  orderId: "o1",
  kind: UndoKind.RETURN,
  stage: UndoStage.IN_DISPUTE,
  channel: UndoChannel.SELLER_CASH,
  asked: 80000,
  money: 75290,
  ...over,
});

const claim = (over: Partial<ViewUndo> = {}) =>
  undo({
    undoId: "",
    channel: UndoChannel.UNSPECIFIED,
    money: 0,
    ...over,
  });

const sentence = (u: ViewUndo, reader: UndoReader, locale?: "vi" | "en") =>
  undoSentence(u, reader, PaymentMethod.COD, locale);

const everything = (u: ViewUndo, reader: UndoReader) =>
  [sentence(u, reader), ...undoFacts(u, reader)].join(" ");

const body = (code: string, params: ViewNoticeParams) =>
  noticeText({ code, params: { orderId: "o1", ...params } }).body;

describe("words of a dispute", () => {
  it("names the disputed amount", () => {
    const rejected = claim();
    const decided = undo({ xu: 7106 });
    for (const reader of READERS) {
      expect(sentence(rejected, reader)).toContain("khoản 80.000đ");
      expect(sentence(decided, reader)).toContain("khoản 75.290đ");
      for (const u of [rejected, decided])
        expect(everything(u, reader)).not.toMatch(/\d{4}|trước|\{|\}/);
    }
    expect(undoFacts(decided, "buyer")).toContain(
      "7.106 xu sẽ về tài khoản xu của bạn.",
    );
  });

  it("adds no line about missing money to a disputed claim", () => {
    for (const reader of READERS)
      for (const asked of [80000, 0]) {
        expect(undoFacts(claim({ asked }), reader)).toEqual([]);
        expect(undoFacts(claim({ asked }), reader, "en")).toEqual([]);
      }
  });

  it("names no amount for a claim that asked for nothing", () => {
    const u = claim({ asked: 0 });
    const words: Record<UndoReader, [string, string]> = {
      buyer: [
        "Agora đang xem xét khiếu nại của bạn.",
        "Agora is looking at your dispute.",
      ],
      seller: [
        "Người mua đã khiếu nại. Agora đang xem xét.",
        "The buyer opened a dispute. Agora is looking at it.",
      ],
      staff: [
        "Có khiếu nại đang chờ phán quyết.",
        "A dispute is waiting for a ruling.",
      ],
    };
    for (const reader of READERS) {
      const [vi, en] = words[reader];
      expect(sentence(u, reader)).toBe(vi);
      expect(undoSentence(u, reader, PaymentMethod.COD, "en")).toBe(en);
    }
    const notice = (language: "vi" | "en") =>
      noticeText(
        { code: "DISPUTE_OPENED_SELLER", params: { orderId: "o1" } },
        language,
      ).body;
    expect(notice("vi")).toBe(
      "Đơn #o1: người mua đã khiếu nại. Agora đang xem xét.",
    );
    expect(notice("en")).toBe(
      "Order #o1: a dispute is open. Agora is looking at it.",
    );
    expect(body("DISPUTE_OPENED_SELLER", { orderMoneyHeld: true })).toBe(
      "Đơn #o1: người mua đã khiếu nại. Agora đang xem xét. Tiền của đơn này được giữ đến khi có kết quả.",
    );
  });

  it("shows a report during a dispute", () => {
    const line = "Người bán báo đã trả 75.290đ.";
    for (const reader of READERS) {
      const reported = undo({ cashReported: true });
      expect(undoFacts(reported, reader)).toContain(line);
      expect(undoFacts(undo(), reader)).not.toContain(line);
      expect(everything(reported, reader)).not.toMatch(ARRIVAL);
    }
  });

  it("names held money only to the seller of an online order", () => {
    const held = "Tiền của đơn này được giữ đến khi có kết quả.";
    const online = claim({ orderMoneyHeld: true });
    expect(undoFacts(online, "seller")).toContain(held);
    expect(undoFacts(online, "buyer")).not.toContain(held);
    expect(undoFacts(online, "staff")).not.toContain(held);
    for (const reader of READERS)
      expect(undoFacts(claim(), reader)).not.toContain(held);

    const missing = "Đã giữ tiền nhưng chưa nhận được thông báo về khiếu nại.";
    const unconfirmed = claim({
      stage: UndoStage.RETURN_REJECTED,
      disputeUnconfirmed: true,
    });
    expect(undoFacts(unconfirmed, "staff")).toContain(missing);
    for (const reader of ["buyer", "seller"] as const)
      expect(undoFacts(unconfirmed, reader)).not.toContain(missing);
  });

  it("names the ruling for a part that was awarded", () => {
    const refund = (awarded: number) =>
      undoFacts(
        undo({ stage: UndoStage.REFUND_BOOKING, money: 50000, awarded }),
        "staff",
      );
    const rest = "vì phần còn lại của đơn không đủ.";
    expect(refund(50000)).toEqual([
      "Yêu cầu 80.000đ, Agora chấp nhận 50.000đ theo phán quyết.",
    ]);
    expect(refund(60000)).toEqual([
      `Yêu cầu 80.000đ, chấp nhận 50.000đ ${rest}`,
      "Yêu cầu 80.000đ, Agora chấp nhận 60.000đ theo phán quyết.",
    ]);
    expect(refund(0)).toEqual([`Yêu cầu 80.000đ, chấp nhận 50.000đ ${rest}`]);
  });

  it("says how far the wallet is held", () => {
    const owed = undo({ stage: UndoStage.SELLER_OWES_RULED });
    for (const text of [
      sentence(owed, "seller"),
      body("SELLER_OWES_RULED_SELLER", { amount: "75290" }),
    ]) {
      expect(text).toContain("75.290đ");
      expect(text).toContain("người mua");
      expect(text).toContain("bị giữ tới 75.290đ");
      expect(text).not.toMatch(/trong ví|đang có/);
    }
  });

  it.each([
    [
      "vi",
      'đến khi người mua xác nhận đã nhận, hoặc hết hạn phản hồi của họ sau khi bạn báo đã trả. Trả xong hãy bấm "Đã trả".',
    ],
    [
      "en",
      'until the buyer confirms receipt, or until their time to answer ends after you report the payment. Once paid, press "Paid".',
    ],
  ] as const)(
    "ends the hold of the notice as the card does and names the step (%s)",
    (locale, end) => {
      const owed = undo({ stage: UndoStage.SELLER_OWES_RULED });
      const notice = noticeText(
        {
          code: "SELLER_OWES_RULED_SELLER",
          params: { orderId: "o1", amount: "75290" },
        },
        locale,
      ).body;
      expect(notice).toContain(end);
      expect(sentence(owed, "seller", locale)).toContain(end);
    },
  );

  it("asks the seller for the goods of a ruling only when units come back", () => {
    const back =
      " Khi nhận lại 2 sản phẩm, hãy báo bao nhiêu sản phẩm bán lại được.";
    for (const code of ["RULED_REFUND_SELLER", "SELLER_OWES_RULED_SELLER"]) {
      const bare = body(code, { amount: "75290" });
      expect(bare).not.toMatch(/sản phẩm|\{|\}/);
      expect(body(code, { amount: "75290", units: 2 })).toBe(`${bare}${back}`);
      const english = (units?: number) =>
        noticeText(
          { code, params: { orderId: "o1", amount: "75290", units } },
          "en",
        ).body;
      expect(english(2)).toBe(
        `${english()} When the goods are back (units: 2), say how many can be sold again.`,
      );
    }
  });

  it("a lost dispute names what became of the cash", () => {
    const codes: [string, string, string, string, string][] = [
      [
        "DISPUTE_NOT_UPHELD_BUYER",
        "Người bán vẫn cần trả bạn 75.290đ tiền mặt.",
        "Người bán báo đã trả 75.290đ. Nếu chưa nhận được, hãy khiếu nại trước 00:00:00 3/11/2026.",
        "Người bán không còn phải trả bạn 75.290đ.",
        "Đơn #o1: Agora đã xem xét và không chấp nhận khiếu nại của bạn.",
      ],
      [
        "DISPUTE_NOT_UPHELD_SELLER",
        "Bạn vẫn cần trả 75.290đ tiền mặt cho người mua.",
        "Hãy chờ người mua xác nhận đã nhận 75.290đ.",
        "Bạn không còn phải trả 75.290đ.",
        "Đơn #o1: Agora không chấp nhận khiếu nại của người mua.",
      ],
    ];
    for (const [code, owes, said, closed, bare] of codes) {
      const of = (cashState?: string, amount: string | undefined = "75290") =>
        body(code, { cashState, amount, deadline: DEADLINE });
      expect(of("SELLER_OWES")).toBe(`${bare} ${owes}`);
      expect(of("SELLER_SAYS_PAID")).toBe(`${bare} ${said}`);
      expect(of("CASH_CLOSED")).toBe(`${bare} ${closed}`);
      expect(of("UNKNOWN")).toBe(bare);
      expect(of(undefined)).toBe(bare);
      expect(body(code, { cashState: "SELLER_OWES" })).toBe(bare);
    }
  });

  it("maps the award of a dispute and the fields of a held refund", () => {
    expect(
      mapDispute(
        new Dispute({
          awardedValue: 5n,
          awardLimit: 9n,
          awardFixed: true,
        }),
      ),
    ).toMatchObject({ awardedValue: 5, awardLimit: 9, awardFixed: true });
    const at = Timestamp.fromDate(new Date(DEADLINE));
    expect(
      mapUndo(
        new OrderUndo({
          cashReported: true,
          awardedValue: 5n,
          disputeId: "d1",
          disputeOpenedAt: at,
          disputeUnconfirmed: true,
          orderMoneyHeld: true,
        }),
      ),
    ).toMatchObject({
      cashReported: true,
      awarded: 5,
      disputeId: "d1",
      disputeOpenedAt: DEADLINE,
      disputeUnconfirmed: true,
      orderMoneyHeld: true,
    });
  });
});
