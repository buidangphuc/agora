import type { ViewQuote } from "@/lib/gateway/undos";
import { setupUser } from "@/test/user";
import { DisputeReason } from "@fe-platform/contract/platform/engagement/v1/engagement_pb";
import {
  CancelReason,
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
} from "@fe-platform/contract/platform/order/v1/order_pb";
import {
  PaymentMethod,
  UndoBookingState,
  UndoRefusal,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";
import {
  type ViewUndo,
  undoBadge,
  undoFacts,
  undoSentence,
} from "@fe-platform/contract/views/undos";
import { violations } from "@fe-platform/ui/testing/axe";
import { render, screen, waitFor, within } from "@testing-library/react";
import React from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { SellerReturns } from "./SellerReturns";
import {
  approveReturnAction,
  quoteUndoAction,
  recordGoodsBackAction,
  refundReturnAction,
  rejectReturnAction,
  reportCashPaidAction,
} from "./actions";

vi.mock("./actions", () => ({
  approveReturnAction: vi.fn(),
  rejectReturnAction: vi.fn(),
  refundReturnAction: vi.fn(),
  reportCashPaidAction: vi.fn(),
  quoteUndoAction: vi.fn(),
  recordGoodsBackAction: vi.fn(),
}));
const toast = { success: vi.fn(), error: vi.fn(), info: vi.fn() };
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => toast,
}));

const { APPROVE, REJECT, REFUND_NOW, REPORT_CASH_PAID, RECORD_GOODS_BACK } =
  UndoAction;

function undo(over: Partial<ViewUndo> = {}): ViewUndo {
  return {
    key: "r1",
    undoId: "",
    returnId: "r1",
    orderId: "o1",
    kind: UndoKind.RETURN,
    stage: UndoStage.RETURN_WAITING_SELLER,
    channel: UndoChannel.PROVIDER,
    borneBy: UndoBearer.SELLER,
    actor: UndoActor.UNSPECIFIED,
    openedAt: "2026-12-20T03:00:00.000Z",
    stageAt: "2026-12-20T03:00:00.000Z",
    deadlineAt: "",
    asked: 82396,
    money: 75290,
    xu: 7106,
    estimated: true,
    partsUnknown: false,
    xuReturned: false,
    paidByHand: false,
    cancelReason: CancelReason.UNSPECIFIED,
    returnReason: ReturnReason.DEFECTIVE,
    rejectReason: ReturnRejectReason.UNSPECIFIED,
    returnNote: "",
    staffNote: "",
    platformVoucher: 0,
    sellerNet: 0,
    bookingState: UndoBookingState.UNSPECIFIED,
    refusal: UndoRefusal.UNSPECIFIED,
    cashReported: false,
    awarded: 0,
    disputeId: "",
    disputeOpenedAt: "",
    disputeUnconfirmed: false,
    orderMoneyHeld: false,
    actions: [APPROVE, REJECT],
    returnKind: ReturnKind.GOODS,
    lines: [],
    stockState: UndoStockState.NONE,
    shipping: 0,
    ...over,
  };
}

const approved = (over: Partial<ViewUndo> = {}) =>
  undo({
    stage: UndoStage.REFUND_SCHEDULED,
    actions: [REFUND_NOW, REJECT],
    ...over,
  });

const owed = (over: Partial<ViewUndo> = {}) =>
  undo({
    undoId: "u1",
    channel: UndoChannel.SELLER_CASH,
    stage: UndoStage.SELLER_OWES_CASH,
    money: 30000,
    xu: 0,
    asked: 30000,
    estimated: false,
    actions: [REPORT_CASH_PAID],
    ...over,
  });

const quote = (over: Partial<ViewQuote> = {}): ViewQuote => ({
  asked: 82396,
  money: 75290,
  xu: 7106,
  goods: 82396,
  shipping: 0,
  channel: UndoChannel.PROVIDER,
  goodsLeft: 82396,
  shippingLeft: 0,
  platformVoucher: 0,
  ...over,
});

const quoted = (over: Partial<ViewQuote> = {}) =>
  vi
    .mocked(quoteUndoAction)
    .mockResolvedValue({ status: "ok", quote: quote(over) });

function renderUndos(undos: ViewUndo[], method = PaymentMethod.MOCK_MOMO) {
  return render(
    <SellerReturns
      orderId="o1"
      method={method}
      list={{
        status: "ok",
        undos,
        canRequestReturn: false,
        canCancel: false,
      }}
    />,
  );
}

const LABELS = ["Duyệt", "Từ chối", "Hoàn tiền", "Đã trả", "Nhập lại kho"];
const names = () =>
  screen
    .queryAllByRole("button")
    .map((b) => b.textContent)
    .filter((t) => LABELS.includes(t ?? ""));

const inDialog = (name: string) =>
  within(screen.getByRole("dialog")).getByRole("button", { name });
const confirmButton = () => inDialog("Xác nhận hoàn tiền");

beforeEach(() => vi.clearAllMocks());

describe("SellerReturns list", () => {
  const OPEN: Partial<Record<UndoStage, UndoAction[]>> = {
    [UndoStage.RETURN_WAITING_SELLER]: [APPROVE, REJECT],
    [UndoStage.REFUND_SCHEDULED]: [REJECT, REFUND_NOW],
    [UndoStage.SELLER_OWES_CASH]: [REPORT_CASH_PAID],
  };
  const LABEL: Partial<Record<UndoAction, string>> = {
    [APPROVE]: "Duyệt",
    [REJECT]: "Từ chối",
    [REFUND_NOW]: "Hoàn tiền",
    [REPORT_CASH_PAID]: "Đã trả",
  };
  const stages = Object.values(UndoStage).filter(
    (s): s is UndoStage => typeof s === "number" && s !== 0,
  );

  it("draws every stage for the seller", async () => {
    for (const method of [PaymentMethod.MOCK_MOMO, PaymentMethod.COD]) {
      for (const stage of [...stages, 99 as UndoStage]) {
        const row = undo({
          stage,
          undoId: "u1",
          estimated: false,
          sellerNet: -17483,
          channel:
            method === PaymentMethod.COD
              ? UndoChannel.SELLER_CASH
              : UndoChannel.PROVIDER,
          actions: OPEN[stage] ?? [],
        });
        const view = renderUndos([row], method);
        expect(screen.getByTestId("undo-badge").textContent).toBe(
          undoBadge(stage),
        );
        expect(screen.getByTestId("undo-sentence").textContent).toBe(
          undoSentence(row, "seller", method),
        );
        for (const fact of undoFacts(row, "seller")) {
          expect(screen.getByText(fact)).toBeInTheDocument();
        }
        expect(names()).toEqual((OPEN[stage] ?? []).map((a) => LABEL[a]));
        expect(await violations(view.container)).toEqual([]);
        view.unmount();
      }
    }
  });

  it("gives an unknown stage no button", () => {
    renderUndos([undo({ stage: 99 as UndoStage })]);
    expect(screen.getByTestId("undo-sentence")).toHaveTextContent(
      "Chưa đọc được trạng thái này.",
    );
    expect(names()).toEqual([]);
  });

  it("marks each row with its return and its buttons with their act", () => {
    renderUndos([
      undo(),
      approved({ key: "r2", returnId: "r2" }),
      owed({ key: "u3", returnId: "r3" }),
    ]);
    const rows = screen.getAllByTestId("seller-return");
    expect(rows.map((r) => r.dataset.returnId)).toEqual(["r1", "r2", "r3"]);
    for (const [row, ids] of [
      [rows[0], ["undo-action-approve", "undo-action-reject"]],
      [rows[1], ["undo-action-reject", "undo-action-refund"]],
      [rows[2], ["undo-action-cash-paid"]],
    ] as const) {
      expect(
        within(row)
          .getAllByRole("button")
          .map((b) => b.dataset.testid),
      ).toEqual(ids);
    }
  });

  it("says that there is nothing when the list is empty", () => {
    renderUndos([]);
    expect(
      screen.getByText("Chưa có yêu cầu trả hàng hay hoàn tiền"),
    ).toBeInTheDocument();
  });

  it("says that a failed read is not an empty list", async () => {
    const { container } = render(
      <SellerReturns
        orderId="o1"
        method={PaymentMethod.COD}
        list={{ status: "unavailable" }}
      />,
    );
    expect(container).toHaveTextContent("Chưa tải được phần hoàn và trả.");
    expect(screen.getByRole("link", { name: "Thử lại" })).toHaveAttribute(
      "href",
      "/seller/orders/o1?tab=returns",
    );
    expect(container).not.toHaveTextContent("Chưa có yêu cầu");
    expect(screen.queryAllByRole("button")).toEqual([]);
    expect(await violations(container)).toEqual([]);
  });

  it("names a goodwill refund and offers only its cash steps", () => {
    renderUndos(
      [owed({ kind: UndoKind.GOODWILL, returnId: "r1" })],
      PaymentMethod.COD,
    );
    expect(screen.getByText("Hoàn tiền thiện chí")).toBeInTheDocument();
    expect(names()).toEqual(["Đã trả"]);
  });

  it("names the money and the xu of a refund", () => {
    renderUndos([
      undo({
        stage: UndoStage.REFUND_BOOKING,
        undoId: "u1",
        money: 120000,
        xu: 80000,
        estimated: false,
        actions: [],
      }),
    ]);
    expect(screen.getByTestId("seller-return")).toHaveTextContent(
      "120.000đ và 80.000 xu",
    );
  });

  it("a claim without an amount can still be rejected", () => {
    renderUndos([
      undo({
        partsUnknown: true,
        money: 0,
        xu: 0,
        actions: [REJECT],
      }),
      owed({ key: "u2", returnId: "r2" }),
    ]);
    const [unknown, cash] = screen.getAllByTestId("seller-return");
    expect(unknown).toHaveTextContent("Chưa tính được số tiền hoàn.");
    expect(unknown).not.toHaveTextContent("0đ và");
    expect(unknown).not.toHaveTextContent("Hoàn0đ");
    expect(
      within(unknown)
        .getAllByRole("button")
        .map((b) => b.textContent),
    ).toEqual(["Từ chối"]);
    expect(cash).toHaveTextContent("30.000đ");
    expect(within(cash).getByRole("button", { name: "Đã trả" })).toBeEnabled();
  });

  it.each([
    [
      UndoStage.SELLER_OWES_CASH,
      'Trả 30.000đ tiền mặt cho người mua, rồi bấm "Đã trả".',
      ["Đã trả"],
    ],
    [UndoStage.SELLER_SAYS_PAID, "Chờ người mua xác nhận đã nhận 30.000đ.", []],
    [
      UndoStage.SELLER_OWES_RULED,
      "Agora yêu cầu bạn trả 30.000đ tiền mặt cho người mua. Ví của bạn bị giữ tới 30.000đ đến khi người mua xác nhận đã nhận, hoặc hết hạn phản hồi của họ sau khi bạn báo đã trả.",
      [],
    ],
    [UndoStage.UNDO_DONE, "Khoản hoàn này đã xong.", []],
    [UndoStage.CASH_CLOSED, "Agora đã đóng khoản tiền mặt 30.000đ này.", []],
  ])(
    "offers to report the cash only while it is owed: %s",
    (stage, text, buttons) => {
      renderUndos(
        [
          owed({
            stage,
            actions: buttons.length ? [REPORT_CASH_PAID] : [],
          }),
        ],
        PaymentMethod.COD,
      );
      expect(screen.getByTestId("undo-sentence")).toHaveTextContent(text);
      expect(names()).toEqual(buttons);
    },
  );

  it("says when a report without an answer ends by itself", () => {
    renderUndos(
      [
        owed({
          stage: UndoStage.SELLER_SAYS_PAID,
          deadlineAt: "2026-12-27T03:00:00.000Z",
          actions: [],
        }),
      ],
      PaymentMethod.COD,
    );
    expect(screen.getByTestId("undo-sentence")).toHaveTextContent(
      "Chờ người mua xác nhận đã nhận 30.000đ. Nếu người mua không phản hồi, khoản này tự xong vào 10:00:00 27/12/2026.",
    );
  });

  it("keeps the report of the cash during a dispute", () => {
    const disputed = (over: Partial<ViewUndo>) =>
      owed({ stage: UndoStage.IN_DISPUTE, ...over });
    renderUndos(
      [
        disputed({ key: "u1", returnId: "r1" }),
        disputed({
          key: "u2",
          returnId: "r2",
          cashReported: true,
          actions: [],
        }),
      ],
      PaymentMethod.COD,
    );
    const [owing, reported] = screen.getAllByTestId("seller-return");
    for (const row of [owing, reported]) {
      expect(within(row).getByTestId("undo-badge")).toHaveTextContent(
        "Đang khiếu nại",
      );
    }
    expect(
      within(owing)
        .getAllByRole("button")
        .map((b) => b.textContent),
    ).toEqual(["Đã trả"]);
    expect(within(reported).queryAllByRole("button")).toEqual([]);
    expect(owing).not.toHaveTextContent("Người bán báo đã trả");
    expect(reported).toHaveTextContent("Người bán báo đã trả 30.000đ.");
  });

  it("says that the money of the order is held only when the answer does", () => {
    const disputed = (over: Partial<ViewUndo>) =>
      undo({ stage: UndoStage.IN_DISPUTE, actions: [], ...over });
    renderUndos([
      disputed({ orderMoneyHeld: true }),
      disputed({ key: "r2", returnId: "r2" }),
      disputed({
        key: "r3",
        returnId: "r3",
        channel: UndoChannel.SELLER_CASH,
      }),
    ]);
    const held = "Tiền của đơn này được giữ đến khi có kết quả.";
    expect(
      screen
        .getAllByTestId("seller-return")
        .map((row) => row.textContent?.includes(held)),
    ).toEqual([true, false, false]);
  });

  it("keeps the card of a dispute to its sentence", () => {
    renderUndos([undo({ stage: UndoStage.IN_DISPUTE, actions: [] })]);
    expect(screen.getByTestId("undo-sentence")).toHaveTextContent(
      "Người mua khiếu nại về khoản 82.396đ. Agora đang xem xét.",
    );
  });

  it("shows the automatic refund date of an approved return", () => {
    renderUndos([
      approved({ deadlineAt: "2026-12-26T03:00:00.000Z" }),
      approved({ key: "r2", returnId: "r2" }),
    ]);
    const [first, second] = screen.getAllByTestId("undo-sentence");
    expect(first).toHaveTextContent("26/12/2026");
    expect(first).toHaveTextContent("10:00");
    expect(second).not.toHaveTextContent("chậm nhất");
  });
});

describe("SellerReturns acts", () => {
  it("approves only after a confirmation with the quote", async () => {
    quoted();
    vi.mocked(approveReturnAction).mockResolvedValue({ ok: true });
    renderUndos([undo()]);
    const user = setupUser();
    await user.click(screen.getByTestId("undo-action-approve"));
    expect(approveReturnAction).not.toHaveBeenCalled();
    expect(quoteUndoAction).toHaveBeenCalledWith({
      orderId: "o1",
      returnId: "r1",
    });
    await waitFor(() =>
      expect(screen.getByRole("dialog")).toHaveTextContent(
        "Người mua nhận lại75.290đ và 7.106 xu",
      ),
    );
    await waitFor(() => expect(inDialog("Xác nhận duyệt")).toBeEnabled());
    await user.click(inDialog("Xác nhận duyệt"));
    await waitFor(() =>
      expect(approveReturnAction).toHaveBeenCalledWith("r1", "o1"),
    );
    expect(refundReturnAction).not.toHaveBeenCalled();
    expect(toast.success).toHaveBeenCalled();
  });

  it("sends a rejection with the chosen reason", async () => {
    vi.mocked(rejectReturnAction).mockResolvedValue({ ok: true });
    renderUndos([undo()]);
    const user = setupUser();
    await user.click(screen.getByTestId("undo-action-reject"));
    expect(rejectReturnAction).not.toHaveBeenCalled();
    await user.selectOptions(
      screen.getByRole("combobox"),
      "hàng đã qua sử dụng",
    );
    await user.click(inDialog("Xác nhận từ chối"));
    await waitFor(() =>
      expect(rejectReturnAction).toHaveBeenCalledWith(
        "r1",
        "o1",
        ReturnRejectReason.GOODS_USED,
      ),
    );
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  });

  it("refunds only after a confirmation with the quote", async () => {
    quoted();
    vi.mocked(refundReturnAction).mockResolvedValue({ ok: true });
    renderUndos([approved()]);
    const user = setupUser();
    await user.click(screen.getByTestId("undo-action-refund"));
    expect(quoteUndoAction).toHaveBeenCalledTimes(1);
    expect(quoteUndoAction).toHaveBeenCalledWith({
      orderId: "o1",
      returnId: "r1",
    });
    const dialog = screen.getByRole("dialog");
    await waitFor(() =>
      expect(dialog).toHaveTextContent(
        "Người mua nhận lại75.290đ và 7.106 xuAgora hoàn cho người mua. Ví của bạn bị trừ khi khoản hoàn được ghi sổ.",
      ),
    );
    expect(dialog).not.toHaveTextContent("voucher");
    expect(refundReturnAction).not.toHaveBeenCalled();
    expect(await violations(dialog)).toEqual([]);
    await user.click(confirmButton());
    await waitFor(() =>
      expect(refundReturnAction).toHaveBeenCalledWith("r1", "o1"),
    );
  });

  it("says that the amount is being computed", async () => {
    vi.mocked(quoteUndoAction).mockReturnValue(new Promise(() => {}));
    renderUndos([approved()]);
    await setupUser().click(screen.getByTestId("undo-action-refund"));
    expect(screen.getByRole("dialog")).toHaveTextContent(
      "Đang tính số tiền hoàn…",
    );
  });

  it("names the voucher part that Agora takes back online", async () => {
    quoted({ platformVoucher: 10377 });
    renderUndos([approved()]);
    await setupUser().click(screen.getByTestId("undo-action-refund"));
    await waitFor(() =>
      expect(screen.getByRole("dialog")).toHaveTextContent(
        "Voucher sàn thu lại10.377đ",
      ),
    );
  });

  it("refunds a cash return after a confirmation that names the cash", async () => {
    quoted({ channel: UndoChannel.SELLER_CASH });
    vi.mocked(refundReturnAction).mockResolvedValue({ ok: true });
    renderUndos([approved()], PaymentMethod.COD);
    const user = setupUser();
    await user.click(screen.getByTestId("undo-action-refund"));
    await waitFor(() =>
      expect(screen.getByRole("dialog")).toHaveTextContent(
        "Bạn sẽ trả 75.290đ tiền mặt cho người mua. Agora không chuyển khoản tiền này.",
      ),
    );
    await user.click(confirmButton());
    await waitFor(() =>
      expect(refundReturnAction).toHaveBeenCalledWith("r1", "o1"),
    );
    expect(reportCashPaidAction).not.toHaveBeenCalled();
  });

  it.each([
    [7106, 10377, "Ví của bạn bị trừ thêm 17.483đ."],
    [7106, 0, "Ví của bạn bị trừ thêm 7.106đ."],
    [0, 10377, "Ví của bạn bị trừ thêm 10.377đ."],
  ])(
    "says what leaves the wallet of a cash refund",
    async (xu, platformVoucher, text) => {
      quoted({ channel: UndoChannel.SELLER_CASH, xu, platformVoucher });
      renderUndos([approved()], PaymentMethod.COD);
      await setupUser().click(screen.getByTestId("undo-action-refund"));
      await waitFor(() =>
        expect(screen.getByRole("dialog")).toHaveTextContent(text),
      );
    },
  );

  it("names the cash the seller owes and the part that Agora returns", async () => {
    vi.mocked(quoteUndoAction)
      .mockResolvedValueOnce({
        status: "ok",
        quote: quote({
          channel: UndoChannel.SELLER_CASH,
          money: 30000,
          xu: 20000,
        }),
      })
      .mockResolvedValueOnce({
        status: "ok",
        quote: quote({
          channel: UndoChannel.SELLER_CASH,
          money: 200000,
          xu: 0,
        }),
      });
    renderUndos(
      [approved(), approved({ key: "r2", returnId: "r2" })],
      PaymentMethod.COD,
    );
    const user = setupUser();
    const [shared, cash] = screen.getAllByTestId("undo-action-refund");
    await user.click(shared);
    await waitFor(() =>
      expect(screen.getByRole("dialog")).toHaveTextContent(
        "Bạn sẽ trả 30.000đ tiền mặt cho người mua",
      ),
    );
    expect(screen.getByRole("dialog")).toHaveTextContent(
      "30.000đ và 20.000 xu",
    );
    await user.click(screen.getByRole("button", { name: "Hủy" }));
    await user.click(cash);
    await waitFor(() =>
      expect(screen.getByRole("dialog")).toHaveTextContent("200.000đ"),
    );
    expect(screen.getByRole("dialog")).not.toHaveTextContent("xu");
  });

  it("takes nothing more from the wallet of a plain cash refund", async () => {
    quoted({ channel: UndoChannel.SELLER_CASH, xu: 0 });
    renderUndos([approved()], PaymentMethod.COD);
    await setupUser().click(screen.getByTestId("undo-action-refund"));
    await waitFor(() => expect(confirmButton()).toBeEnabled());
    expect(screen.getByRole("dialog")).not.toHaveTextContent("Ví của bạn");
  });

  it.each([
    [
      "online",
      UndoChannel.PROVIDER,
      0,
      0,
      "Voucher đã trả hết tiền hàng nên không có tiền hoàn lại.",
    ],
    [
      "in cash",
      UndoChannel.SELLER_CASH,
      0,
      0,
      "Voucher đã trả hết tiền hàng nên không có tiền hoàn lại.",
    ],
    [
      "online",
      UndoChannel.PROVIDER,
      50000,
      0,
      "Giá trị của đơn đã nằm trong khoản hoàn khác nên yêu cầu này không có thêm tiền.",
    ],
    [
      "in cash",
      UndoChannel.SELLER_CASH,
      50000,
      0,
      "Giá trị của đơn đã nằm trong khoản hoàn khác nên yêu cầu này không có thêm tiền.",
    ],
    [
      "online",
      UndoChannel.PROVIDER,
      0,
      9000,
      "Voucher đã trả hết tiền hàng nên không có tiền hoàn lại.",
    ],
    [
      "in cash",
      UndoChannel.SELLER_CASH,
      0,
      9000,
      "Voucher đã trả hết tiền hàng nên không có tiền hoàn lại.",
    ],
  ])(
    "says that a claim worth nothing gives no money %s: channel %s, asked %s, voucher %s",
    async (_, channel, asked, platformVoucher, sentence) => {
      quoted({ channel, asked, platformVoucher, money: 0, xu: 0, goods: 0 });
      renderUndos([approved()]);
      await setupUser().click(screen.getByTestId("undo-action-refund"));
      const dialog = screen.getByRole("dialog");
      await waitFor(() => expect(dialog).toHaveTextContent(sentence));
      expect(dialog).not.toHaveTextContent(/(^|[^\d.])0đ/);
      expect(dialog).not.toHaveTextContent("cho người mua. Ví");
      if (platformVoucher === 0) {
        expect(dialog).not.toHaveTextContent("Ví của bạn");
        expect(dialog).not.toHaveTextContent("Voucher sàn");
      } else {
        expect(dialog).toHaveTextContent("9.000đ");
        expect(dialog).toHaveTextContent("Voucher sàn thu lại");
      }
    },
  );

  it("a failed quote is not guessed", async () => {
    vi.mocked(quoteUndoAction)
      .mockResolvedValueOnce({ status: "unavailable" })
      .mockResolvedValueOnce({
        status: "refused",
        error: "Đã đổi trạng thái.",
      });
    renderUndos([approved()]);
    const user = setupUser();
    await user.click(screen.getByTestId("undo-action-refund"));
    const dialog = screen.getByRole("dialog");
    await waitFor(() =>
      expect(dialog).toHaveTextContent("Chưa tính được số tiền hoàn."),
    );
    expect(confirmButton()).toBeDisabled();
    expect(dialog).not.toHaveTextContent("75.290đ");
    expect(await violations(dialog)).toEqual([]);

    await user.click(within(dialog).getByRole("button", { name: "Thử lại" }));
    await waitFor(() => expect(dialog).toHaveTextContent("Đã đổi trạng thái."));
    expect(confirmButton()).toBeDisabled();
    expect(dialog).not.toHaveTextContent("75.290đ");
    expect(refundReturnAction).not.toHaveBeenCalled();
  });

  it("drops the quote of a dialog that was closed", async () => {
    let late!: (v: { status: "ok"; quote: ViewQuote }) => void;
    vi.mocked(quoteUndoAction)
      .mockReturnValueOnce(
        new Promise((r) => {
          late = r;
        }),
      )
      .mockResolvedValueOnce({
        status: "ok",
        quote: quote({ money: 50000, xu: 0 }),
      });
    renderUndos([approved(), approved({ key: "r2", returnId: "r2" })]);
    const user = setupUser();
    const [first, second] = screen.getAllByTestId("undo-action-refund");
    await user.click(first);
    await user.click(screen.getByRole("button", { name: "Hủy" }));
    await user.click(second);
    await waitFor(() =>
      expect(screen.getByRole("dialog")).toHaveTextContent(
        "Người mua nhận lại50.000đ",
      ),
    );
    late({ status: "ok", quote: quote() });
    await new Promise((r) => setTimeout(r, 0));
    expect(screen.getByRole("dialog")).toHaveTextContent(
      "Người mua nhận lại50.000đ",
    );
    expect(screen.getByRole("dialog")).not.toHaveTextContent("75.290đ");
  });

  it("keeps the refund dialog open with the refusal inside", async () => {
    quoted();
    vi.mocked(refundReturnAction).mockResolvedValue({
      ok: false,
      error: "return is not approved",
    });
    renderUndos([approved()]);
    const user = setupUser();
    await user.click(screen.getByTestId("undo-action-refund"));
    await waitFor(() => expect(confirmButton()).toBeEnabled());
    await user.click(confirmButton());
    await waitFor(() =>
      expect(
        within(screen.getByRole("dialog")).getByRole("alert"),
      ).toHaveTextContent("return is not approved"),
    );
    expect(confirmButton()).toBeEnabled();
    expect(toast.error).not.toHaveBeenCalled();
  });

  it("reports the cash only after the confirmation, and shows a refusal", async () => {
    vi.mocked(reportCashPaidAction).mockResolvedValue({
      ok: false,
      error: "refused",
    });
    renderUndos([owed()], PaymentMethod.COD);
    const user = setupUser();
    await user.click(screen.getByTestId("undo-action-cash-paid"));
    expect(reportCashPaidAction).not.toHaveBeenCalled();
    expect(screen.getByRole("dialog")).toHaveTextContent(
      "Chỉ xác nhận khi bạn đã trả 30.000đ cho người mua.",
    );
    expect(quoteUndoAction).not.toHaveBeenCalled();
    await user.click(inDialog("Xác nhận đã trả"));
    await waitFor(() =>
      expect(reportCashPaidAction).toHaveBeenCalledWith("r1", "o1"),
    );
    await waitFor(() =>
      expect(
        within(screen.getByRole("dialog")).getByRole("alert"),
      ).toHaveTextContent("refused"),
    );
    expect(toast.error).not.toHaveBeenCalled();
    await user.click(screen.getByRole("button", { name: "Hủy" }));
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("keeps the chosen reason of a rejection that was refused", async () => {
    vi.mocked(rejectReturnAction).mockResolvedValue({
      ok: false,
      error: "refused",
    });
    renderUndos([undo()]);
    const user = setupUser();
    await user.click(screen.getByTestId("undo-action-reject"));
    const reason = String(ReturnRejectReason.GOODS_USED);
    await user.selectOptions(screen.getByLabelText("Lý do từ chối"), reason);
    await user.click(inDialog("Xác nhận từ chối"));
    await waitFor(() =>
      expect(
        within(screen.getByRole("dialog")).getByRole("alert"),
      ).toHaveTextContent("refused"),
    );
    expect(screen.getByLabelText("Lý do từ chối")).toHaveValue(reason);
    expect(toast.error).not.toHaveBeenCalled();
  });

  it("closes the dialog on success", async () => {
    vi.mocked(reportCashPaidAction).mockResolvedValue({ ok: true } as never);
    renderUndos([owed()], PaymentMethod.COD);
    const user = setupUser();
    await user.click(screen.getByTestId("undo-action-cash-paid"));
    await user.click(inDialog("Xác nhận đã trả"));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  });

  it("keeps the dialog of a refused approval with the refusal inside", async () => {
    quoted();
    vi.mocked(approveReturnAction).mockResolvedValue({
      ok: false,
      error: "refused",
    });
    renderUndos([undo()]);
    const user = setupUser();
    await user.click(screen.getByTestId("undo-action-approve"));
    await waitFor(() => expect(inDialog("Xác nhận duyệt")).toBeEnabled());
    await user.click(inDialog("Xác nhận duyệt"));
    await waitFor(() =>
      expect(
        within(screen.getByRole("dialog")).getByRole("alert"),
      ).toHaveTextContent("refused"),
    );
    expect(toast.error).not.toHaveBeenCalled();
    expect(toast.success).not.toHaveBeenCalled();
  });

  it("reads a call that throws as a failure", async () => {
    vi.mocked(reportCashPaidAction).mockRejectedValue(new Error("network"));
    renderUndos([owed()], PaymentMethod.COD);
    const user = setupUser();
    await user.click(screen.getByTestId("undo-action-cash-paid"));
    await user.click(inDialog("Xác nhận đã trả"));
    await waitFor(() =>
      expect(screen.getByRole("alert")).toHaveTextContent(
        "Chưa nhận được kết quả. Vui lòng thử lại.",
      ),
    );
  });

  it("lets the seller report the cash that a ruling made him owe", async () => {
    vi.mocked(reportCashPaidAction).mockResolvedValue({ ok: true } as never);
    renderUndos(
      [owed({ stage: UndoStage.SELLER_OWES_RULED })],
      PaymentMethod.COD,
    );
    expect(screen.getByTestId("undo-sentence")).toHaveTextContent(
      'Trả xong hãy bấm "Đã trả".',
    );
    const user = setupUser();
    await user.click(screen.getByTestId("undo-action-cash-paid"));
    await user.click(inDialog("Xác nhận đã trả"));
    await waitFor(() =>
      expect(reportCashPaidAction).toHaveBeenCalledWith("r1", "o1"),
    );
    expect(toast.success).toHaveBeenCalled();
  });
});

const line = (over: Partial<ViewUndo["lines"][number]> = {}) => ({
  orderItemId: "i1",
  title: "Áo thun",
  variantName: "Đỏ",
  quantity: 2,
  goodsValue: 200000,
  restock: null,
  ...over,
});

describe("SellerReturns lines and goods back", () => {
  it("every offered action has a button", () => {
    const offered: [UndoAction, string][] = [
      [APPROVE, "undo-action-approve"],
      [REJECT, "undo-action-reject"],
      [REFUND_NOW, "undo-action-refund"],
      [REPORT_CASH_PAID, "undo-action-cash-paid"],
      [RECORD_GOODS_BACK, "undo-action-goods-back"],
    ];
    const stages = [
      UndoStage.RETURN_WAITING_SELLER,
      UndoStage.REFUND_SCHEDULED,
      UndoStage.REFUND_BOOKING,
      UndoStage.MONEY_ON_THE_WAY,
      UndoStage.MONEY_STUCK,
      UndoStage.REFUND_REFUSED,
      UndoStage.MONEY_PAID,
      UndoStage.SELLER_OWES_CASH,
      UndoStage.SELLER_SAYS_PAID,
      UndoStage.SELLER_OWES_RULED,
      UndoStage.UNDO_DONE,
      UndoStage.CASH_CLOSED,
    ];
    for (const stage of stages) {
      for (const [action, testId] of offered) {
        const view = renderUndos([
          undo({ stage, undoId: "u1", actions: [action], lines: [line()] }),
        ]);
        expect(
          screen.getAllByRole("button").map((b) => b.dataset.testid),
        ).toEqual([testId]);
        view.unmount();
      }
    }
    for (const over of [
      { returnKind: ReturnKind.REFUND_ONLY },
      { kind: UndoKind.GOODWILL },
    ]) {
      const view = renderUndos([
        undo({
          ...over,
          undoId: "u1",
          stage: UndoStage.UNDO_DONE,
          actions: [],
        }),
      ]);
      expect(screen.queryByRole("button", { name: "Nhập lại kho" })).toBeNull();
      view.unmount();
    }
  });

  it("says what a claim without goods excludes", () => {
    renderUndos([undo({ returnKind: ReturnKind.REFUND_ONLY })]);
    expect(screen.getByTestId("seller-return")).toHaveTextContent(
      "Không gồm phí vận chuyển. Người mua không thể gửi thêm yêu cầu trả hàng cho đơn này.",
    );
  });

  it("shows what comes back", () => {
    renderUndos([
      undo({
        lines: [
          line(),
          line({
            orderItemId: "i2",
            title: "Nón",
            variantName: "",
            quantity: 1,
          }),
        ],
      }),
      undo({
        key: "u2",
        undoId: "u2",
        returnId: "r2",
        stage: UndoStage.UNDO_DONE,
        actions: [],
        lines: [line({ quantity: 1, goodsValue: 100000 })],
      }),
      undo({ key: "r3", returnId: "r3", returnKind: ReturnKind.REFUND_ONLY }),
      owed({ key: "u4", returnId: "r4", kind: UndoKind.GOODWILL }),
    ]);
    const [open, decided, withoutGoods, goodwill] =
      screen.getAllByTestId("seller-return");
    expect(open).toHaveTextContent("Áo thun (Đỏ) × 2");
    expect(open).toHaveTextContent("Nón × 1");
    expect(decided).toHaveTextContent("Áo thun (Đỏ) × 1: 100.000đ");
    expect(withoutGoods).toHaveTextContent("Hoàn tiền, không trả hàng");
    expect(withoutGoods).not.toHaveTextContent("Sản phẩm");
    expect(goodwill).toHaveTextContent("Hoàn tiền thiện chí");
  });

  it("names the fee before the answer", async () => {
    quoted({ money: 429000, xu: 0, goods: 397000, shipping: 32000 });
    renderUndos([
      undo({ money: 429000, xu: 0, shipping: 32000, lines: [line()] }),
      approved({
        key: "r2",
        returnId: "r2",
        money: 429000,
        xu: 0,
        shipping: 32000,
      }),
    ]);
    const [first] = screen.getAllByTestId("seller-return");
    expect(first).toHaveTextContent("sản phẩm bị lỗi");
    expect(first).toHaveTextContent("Trả hàng");
    expect(first).toHaveTextContent("Áo thun (Đỏ) × 2");
    expect(first).toHaveTextContent("429.000đ");
    expect(first).toHaveTextContent("Trong đó có 32.000đ phí vận chuyển.");
    expect(
      within(first).getByRole("button", { name: "Duyệt" }),
    ).toBeInTheDocument();
    await setupUser().click(screen.getByTestId("undo-action-refund"));
    await waitFor(() =>
      expect(screen.getByRole("dialog")).toHaveTextContent(
        "Phí vận chuyển32.000đ",
      ),
    );
  });

  it.each([
    ["online", { money: 82396, xu: 0 }, "82.396đ"],
    [
      "cash below the fee",
      { channel: UndoChannel.SELLER_CASH, money: 20000, xu: 62396 },
      "20.000đ và 62.396 xu",
    ],
  ])("shows the fee as its own row: %s", async (_, over, back) => {
    quoted({ shipping: 32000, goods: 50396, ...over });
    renderUndos([approved()]);
    await setupUser().click(screen.getByTestId("undo-action-refund"));
    const dialog = screen.getByRole("dialog");
    await waitFor(() => expect(dialog).toHaveTextContent("Phí vận chuyển"));
    expect(
      [...dialog.querySelectorAll("dt")].map((dt) => [
        dt.textContent,
        dt.nextElementSibling?.textContent,
      ]),
    ).toEqual([
      ["Tiền hàng", "50.396đ"],
      ["Phí vận chuyển", "32.000đ"],
      ["Người mua nhận lại", back],
    ]);
  });

  it("calls a claim without goods a request", async () => {
    quoted();
    vi.mocked(approveReturnAction).mockResolvedValue({ ok: true });
    vi.mocked(rejectReturnAction).mockResolvedValue({ ok: true });
    renderUndos([undo({ returnKind: ReturnKind.REFUND_ONLY })]);
    const user = setupUser();
    await user.click(screen.getByTestId("undo-action-approve"));
    await waitFor(() => expect(inDialog("Xác nhận duyệt")).toBeEnabled());
    await user.click(inDialog("Xác nhận duyệt"));
    await waitFor(() =>
      expect(toast.success).toHaveBeenCalledWith("Đã duyệt yêu cầu."),
    );
    await user.click(screen.getByTestId("undo-action-reject"));
    const dialog = screen.getByRole("dialog");
    expect(dialog).toHaveTextContent("Từ chối yêu cầu?");
    expect(dialog).not.toHaveTextContent("trả hàng");
    await user.selectOptions(
      screen.getByRole("combobox"),
      "hàng đã qua sử dụng",
    );
    await user.click(inDialog("Xác nhận từ chối"));
    await waitFor(() =>
      expect(toast.success).toHaveBeenCalledWith("Đã từ chối yêu cầu."),
    );
  });
});

describe("SellerReturns dispute records", () => {
  const record = (id: string, returnId: string, reason: string) => ({
    id,
    returnId,
    status: "RESOLVED" as const,
    ruling: "BUYER_FAVOUR" as const,
    reasonCode: DisputeReason.DAMAGED,
    reason,
    createdAt: "2026-12-20T03:00:00.000Z",
  });

  it("draws each record next to the card of its return", () => {
    render(
      <SellerReturns
        orderId="o1"
        method={PaymentMethod.COD}
        list={{
          status: "ok",
          undos: [undo(), undo({ key: "r2", returnId: "r2" })],
          canRequestReturn: false,
          canCancel: false,
        }}
        disputes={{
          status: "ok",
          disputes: [
            record("d2", "r2", "thiếu hàng"),
            record("d1", "r1", "hộp móp"),
            record("d0", "", "không rõ đơn trả"),
          ],
        }}
      />,
    );
    const [first, second] = screen.getAllByTestId("seller-return-entry");
    expect(first).toHaveTextContent("hộp móp");
    expect(first).not.toHaveTextContent("thiếu hàng");
    expect(second).toHaveTextContent("thiếu hàng");
    expect(second).not.toHaveTextContent("hộp móp");
    expect(first).not.toHaveTextContent("không rõ đơn trả");
    expect(screen.getAllByTestId("seller-dispute")).toHaveLength(3);
    for (const card of screen.getAllByTestId("seller-return")) {
      expect(within(card).queryByTestId("seller-dispute")).toBeNull();
    }
  });

  it("says approval without promising money", async () => {
    vi.mocked(quoteUndoAction).mockResolvedValue({
      status: "unavailable",
    });
    renderUndos([undo({ actions: [APPROVE] })]);
    await setupUser().click(screen.getByTestId("undo-action-approve"));
    expect(screen.getByRole("dialog")).toHaveTextContent(
      "Khoản hoàn cho người mua được tính như dưới đây.",
    );
  });
});
