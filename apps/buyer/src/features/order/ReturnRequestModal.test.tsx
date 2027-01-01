import { setupUser } from "@/test/user";
import { UndoChannel } from "@fe-platform/contract/platform/order/v1/order_pb";
import { violations } from "@fe-platform/ui/testing/axe";
import { act, render, screen, waitFor, within } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import type { ViewOrderItem } from "@/lib/gateway/orders";
import type { QuoteAsk, QuoteResult, ViewQuote } from "@/lib/gateway/undos";

import { ReturnRequestButton, ReturnRequestForm } from "./ReturnRequestModal";
import { createReturnRequestAction } from "./actions";
import { quoteUndoAction } from "./undoActions";

vi.mock("./actions", () => ({ createReturnRequestAction: vi.fn() }));
vi.mock("./undoActions", () => ({ quoteUndoAction: vi.fn() }));
const toast = { success: vi.fn(), error: vi.fn(), info: vi.fn() };
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => toast,
}));

const UNKNOWN_TEXT =
  "Chưa nhận được kết quả. Hãy bấm gửi lại trên biểu mẫu này, yêu cầu sẽ không bị tạo hai lần.";
const BLOCKED_TEXT =
  "Đơn này đã có yêu cầu hoàn tiền không trả hàng, nên bạn không thể gửi thêm yêu cầu trả hàng.";
const SENT_BEFORE = "Yêu cầu này đã được gửi trước đó và đã có kết quả.";

const item = (id: string, over: Partial<ViewOrderItem> = {}) =>
  ({
    id,
    listingId: "l1",
    variantId: id,
    title: "Áo thun",
    variantName: "Đỏ",
    quantity: 2,
    unitPrice: 99000,
    imageUrl: "",
    bundleId: "",
    bundleDiscount: 0,
    ...over,
  }) as ViewOrderItem;

const LINES = [item("i1"), item("i2", { variantName: "Xanh" })];

interface World {
  left: Record<string, number>;
  claimLimit: number;
  goodsBlocked: boolean;
}

let world: World;

function quote(over: Partial<ViewQuote> = {}): ViewQuote {
  return {
    asked: 0,
    money: 0,
    xu: 0,
    goods: 0,
    shipping: 0,
    channel: UndoChannel.PROVIDER,
    goodsLeft: 397000,
    shippingLeft: 32000,
    lines: Object.entries(world.left).map(([orderItemId, left]) => ({
      orderItemId,
      left,
    })),
    claimLimit: world.claimLimit,
    goodsBlocked: world.goodsBlocked,
    ...over,
  };
}

const ok = (over: Partial<ViewQuote> = {}): QuoteResult => ({
  status: "ok",
  quote: quote(over),
});

function priced(ask: QuoteAsk): QuoteResult {
  if (ask.ask !== "newReturn") return ok();
  const { claim } = ask;
  if (claim.kind === "REFUND_ONLY") {
    return ok({
      asked: claim.amount,
      money: claim.amount,
      goods: claim.amount,
    });
  }
  const units = claim.lines.reduce((sum, line) => sum + line.quantity, 0);
  const goods = units * 99000;
  const shipping = claim.reason === "DEFECTIVE" ? 32000 : 0;
  return ok({
    asked: goods + shipping,
    money: goods + shipping,
    goods,
    shipping,
  });
}

const onDefault = async (ask: QuoteAsk) => priced(ask);

const tree = (returnIds: string[] | undefined, lines = LINES) => (
  <ReturnRequestForm orderId="o1" lines={lines} returnIds={returnIds}>
    <ReturnRequestButton />
  </ReturnRequestForm>
);

async function open(lines = LINES) {
  const view = render(tree([], lines));
  const user = setupUser();
  await user.click(opener());
  return { ...view, user };
}

const opener = () => screen.getByRole("button", { name: "Yêu cầu trả hàng" });
const dialog = () => screen.getByRole("dialog");
const submit = () => screen.getByTestId("return-submit");
const reason = () => screen.getByTestId("return-reason");
const amount = () => screen.getByTestId("return-amount");
const note = () => screen.getByTestId("return-reason-detail");
const goodsChoice = () => screen.getByTestId("return-kind-goods");
const moneyChoice = () => screen.getByTestId("return-kind-refund-only");
const live = () => screen.getByTestId("return-quote");
const count = (name = "Áo thun (Đỏ)") =>
  screen.getByRole("spinbutton", { name: `Số lượng ${name}` });
const plus = (name = "Áo thun (Đỏ)") =>
  screen.getByRole("button", { name: `Tăng số lượng ${name}` });

async function loaded() {
  await screen.findAllByRole("spinbutton");
}

async function quoted() {
  await waitFor(() => expect(submit()).toBeEnabled());
  await waitFor(() => expect(live()).toHaveTextContent("Bạn nhận lại"));
}

const asks = () => vi.mocked(quoteUndoAction).mock.calls.map(([a]) => a);
const contents = () => asks().filter((a) => a.ask === "newReturn");
const leftAsks = () => asks().filter((a) => a.ask === "whatIsLeft");
const calls = () => vi.mocked(createReturnRequestAction).mock.calls;
const keys = () => calls().map((c) => c[3]);

async function fill(user: ReturnType<typeof setupUser>) {
  await loaded();
  await user.selectOptions(reason(), "DEFECTIVE");
  await user.click(plus());
  await quoted();
}

beforeEach(() => {
  vi.clearAllMocks();
  world = { left: { i1: 2, i2: 2 }, claimLimit: 397000, goodsBlocked: false };
  vi.mocked(quoteUndoAction).mockImplementation(onDefault);
  vi.mocked(createReturnRequestAction).mockResolvedValue({
    ok: true,
    repeated: false,
  });
});

describe("ReturnRequestModal", () => {
  it("opens with both kinds and nothing chosen", async () => {
    await open();
    await loaded();
    expect(asks()).toEqual([{ orderId: "o1", ask: "whatIsLeft" }]);
    expect(goodsChoice()).toBeChecked();
    expect(moneyChoice()).not.toBeChecked();
    expect(count()).toHaveValue("0");
    expect(dialog()).toHaveTextContent("Còn trả được 2");
    expect(dialog()).not.toHaveTextContent("99.000đ");
    expect(live()).toHaveTextContent(
      "Chọn lý do và sản phẩm để xem số tiền hoàn.",
    );
    expect(submit()).toBeEnabled();
    expect(await violations(document.body)).toEqual([]);
  });

  it("offers the reasons of each kind", async () => {
    const { user } = await open();
    await loaded();
    const values = () =>
      within(reason())
        .getAllByRole("option")
        .map((o) => (o as HTMLOptionElement).value)
        .filter(Boolean);
    expect(values()).toEqual([
      "CHANGED_MIND",
      "DEFECTIVE",
      "WRONG_ITEM",
      "DAMAGED",
      "OTHER",
    ]);
    await user.click(moneyChoice());
    expect(values()).toEqual([
      "NOT_RECEIVED",
      "DAMAGED",
      "DEFECTIVE",
      "WRONG_ITEM",
      "OTHER",
    ]);
  });

  it("starts at 1 when one unit is left in all", async () => {
    world.left = { i1: 0, i2: 1 };
    await open();
    await loaded();
    expect(count("Áo thun (Xanh)")).toHaveValue("1");
    expect(dialog()).toHaveTextContent("Không còn sản phẩm nào có thể trả.");
    expect(
      screen.queryByRole("spinbutton", { name: "Số lượng Áo thun (Đỏ)" }),
    ).toBeNull();
  });

  it("the quote follows the amount", async () => {
    const waiting: [QuoteAsk, (r: QuoteResult) => void][] = [];
    vi.mocked(quoteUndoAction).mockImplementation((ask) =>
      ask.ask === "newReturn"
        ? new Promise((resolve) => {
            waiting.push([ask, resolve]);
          })
        : onDefault(ask),
    );
    const { user } = await open();
    await loaded();
    expect(asks()).toEqual([{ orderId: "o1", ask: "whatIsLeft" }]);
    await user.selectOptions(reason(), "DEFECTIVE");
    await user.click(plus());
    await waitFor(() => expect(waiting).toHaveLength(1));
    expect(submit()).toBeDisabled();
    expect(live()).toHaveTextContent("Đang tính số tiền hoàn…");
    await user.click(plus());
    await waitFor(() => expect(waiting).toHaveLength(2));
    const [one, two] = waiting as [
      (typeof waiting)[number],
      (typeof waiting)[number],
    ];
    expect(two[0]).toEqual({
      orderId: "o1",
      ask: "newReturn",
      claim: {
        kind: "GOODS",
        reason: "DEFECTIVE",
        lines: [{ orderItemId: "i1", quantity: 2 }],
      },
    });
    await act(async () => two[1](priced(two[0])));
    await act(async () => one[1](priced(one[0])));
    expect(live()).toHaveTextContent("Bạn nhận lại 230.000đ, dự kiến.");
    expect(live()).toHaveTextContent("Trong đó có 32.000đ phí vận chuyển.");
    expect(submit()).toBeEnabled();
  });

  it("names cash and what comes back", async () => {
    vi.mocked(quoteUndoAction).mockImplementation(async (ask) =>
      ask.ask === "newReturn"
        ? ok({
            asked: 82396,
            money: 75290,
            xu: 7106,
            goods: 82396,
            channel: UndoChannel.SELLER_CASH,
          })
        : onDefault(ask),
    );
    const { user } = await open();
    await fill(user);
    expect(live()).toHaveTextContent(
      "Bạn nhận lại 75.290đ và 7.106 xu, dự kiến.",
    );
    expect(live()).toHaveTextContent("Người bán trả bạn 75.290đ tiền mặt.");
  });

  it("a failed quote is not guessed", async () => {
    let down: "whatIsLeft" | "newReturn" | "none" = "whatIsLeft";
    vi.mocked(quoteUndoAction).mockImplementation(async (ask) =>
      ask.ask === down ? { status: "unavailable" } : priced(ask),
    );
    const { user } = await open();
    await waitFor(() =>
      expect(dialog()).toHaveTextContent("Chưa tính được số tiền hoàn."),
    );
    expect(screen.queryByTestId("return-lines")).toBeNull();
    expect(submit()).toBeDisabled();
    down = "newReturn";
    await user.click(within(dialog()).getByRole("button", { name: "Thử lại" }));
    await loaded();
    await user.selectOptions(reason(), "DEFECTIVE");
    await user.click(plus());
    await waitFor(() =>
      expect(dialog()).toHaveTextContent("Chưa tính được số tiền hoàn."),
    );
    expect(dialog()).not.toHaveTextContent("Bạn nhận lại");
    expect(submit()).toBeDisabled();
    down = "none";
    await user.click(within(dialog()).getByRole("button", { name: "Thử lại" }));
    await quoted();
  });

  it("shows the reason of a refused quote and asks what is left again", async () => {
    vi.mocked(quoteUndoAction).mockImplementation(async (ask) =>
      ask.ask === "newReturn"
        ? { status: "refused", error: "hết hạn trả hàng" }
        : priced(ask),
    );
    const { user } = await open();
    await loaded();
    await user.selectOptions(reason(), "DEFECTIVE");
    await user.click(plus());
    await waitFor(() => expect(leftAsks()).toHaveLength(2));
    expect(within(dialog()).getAllByText("hết hạn trả hàng")).toHaveLength(1);
    expect(submit()).toBeDisabled();
  });

  it("blocks an invalid form with inline errors and calls no action", async () => {
    const { user } = await open();
    await loaded();
    await user.click(submit());
    expect(screen.getByText("Vui lòng chọn lý do.")).toBeInTheDocument();
    expect(
      screen.getByText("Vui lòng chọn sản phẩm muốn trả."),
    ).toBeInTheDocument();
    expect(reason()).toHaveFocus();
    expect(await violations(document.body)).toEqual([]);

    await user.selectOptions(reason(), "OTHER");
    await user.click(submit());
    expect(count()).toHaveFocus();
    await user.click(plus());
    await user.click(submit());
    expect(screen.getByText("Vui lòng mô tả lý do.")).toBeInTheDocument();
    expect(note()).toHaveFocus();
    expect(note()).toHaveAttribute("maxlength", "500");

    await user.click(moneyChoice());
    await user.selectOptions(reason(), "DAMAGED");
    await user.click(submit());
    expect(
      screen.getByText("Vui lòng nhập số tiền muốn hoàn."),
    ).toBeInTheDocument();
    expect(amount()).toHaveFocus();
    await user.type(amount(), "400000");
    expect(
      screen.getByText("Chỉ có thể hoàn tối đa 397.000đ."),
    ).toBeInTheDocument();
    await user.click(submit());
    expect(createReturnRequestAction).not.toHaveBeenCalled();
    expect(dialog()).toBeInTheDocument();
  });

  it("sends a valid return and closes", async () => {
    let resolve: (v: { ok: true; repeated: boolean }) => void = () => {};
    vi.mocked(createReturnRequestAction).mockReturnValue(
      new Promise((r) => {
        resolve = r;
      }),
    );
    const { user } = await open();
    await fill(user);
    await user.type(note(), " rách ");
    await user.click(submit());
    await waitFor(() => expect(submit()).toBeDisabled());
    expect(reason()).toBeDisabled();
    expect(count()).toBeDisabled();
    expect(goodsChoice()).toBeDisabled();
    await user.keyboard("{Escape}");
    expect(dialog()).toBeInTheDocument();
    await act(async () => resolve({ ok: true, repeated: false }));
    expect(calls()).toEqual([
      [
        "o1",
        {
          kind: "GOODS",
          reason: "DEFECTIVE",
          lines: [{ orderItemId: "i1", quantity: 1 }],
        },
        "rách",
        expect.stringMatching(/^[A-Za-z0-9._:-]{1,64}$/),
      ],
    ]);
    expect(toast.success).toHaveBeenCalledWith("Đã gửi yêu cầu.");
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  });

  it("sends a claim without goods", async () => {
    const { user } = await open();
    await loaded();
    await user.click(moneyChoice());
    await user.selectOptions(reason(), "NOT_RECEIVED");
    await user.type(amount(), "397000");
    await quoted();
    await user.click(submit());
    await waitFor(() => expect(calls()).toHaveLength(1));
    expect(calls()[0]?.[1]).toEqual({
      kind: "REFUND_ONLY",
      reason: "NOT_RECEIVED",
      amount: 397000,
    });
  });

  it("offers no amount when nothing of the goods is left", async () => {
    world.claimLimit = 0;
    const { user } = await open();
    await loaded();
    await user.click(moneyChoice());
    expect(screen.queryByTestId("return-amount")).toBeNull();
    expect(dialog()).toHaveTextContent("Không còn tiền hàng nào có thể hoàn.");
  });

  it("keeps the Modal open and toasts the error when the action fails", async () => {
    vi.mocked(createReturnRequestAction).mockResolvedValue({
      ok: false,
      error: "boom",
    });
    const { user } = await open();
    await fill(user);
    await user.click(submit());
    await waitFor(() => expect(toast.error).toHaveBeenCalledWith("boom"));
    await quoted();
    expect(count()).toHaveValue("1");
    expect(within(dialog()).getByRole("alert")).toHaveTextContent("boom");
  });

  it("asks again when the call is refused", async () => {
    vi.mocked(createReturnRequestAction).mockImplementation(async () => {
      world.left = { i1: 1, i2: 2 };
      return { ok: false, error: "đã có người giữ" };
    });
    const { user, unmount } = await open();
    await loaded();
    await user.selectOptions(reason(), "DEFECTIVE");
    await user.click(plus());
    await user.click(plus());
    await quoted();
    await user.click(submit());
    await waitFor(() => expect(leftAsks()).toHaveLength(2));
    await waitFor(() => expect(dialog()).toHaveTextContent("Còn trả được 1"));
    expect(count()).toHaveValue("2");
    expect(count()).toHaveAttribute("aria-invalid", "true");
    expect(dialog()).toHaveTextContent("đã có người giữ");
    await user.click(submit());
    expect(count()).toHaveFocus();
    expect(calls()).toHaveLength(1);
    unmount();

    world = { left: { i1: 2, i2: 2 }, claimLimit: 397000, goodsBlocked: false };
    vi.mocked(createReturnRequestAction).mockImplementation(async () => {
      world = { ...world, claimLimit: 100000, goodsBlocked: true };
      return { ok: false, error: BLOCKED_TEXT };
    });
    const second = await open();
    await fill(second.user);
    await second.user.click(submit());
    await waitFor(() => expect(goodsChoice()).toBeDisabled());
    expect(moneyChoice()).toBeChecked();
    expect(within(dialog()).getAllByText(BLOCKED_TEXT)).toHaveLength(1);
    expect(dialog()).toHaveTextContent("Tối đa 100.000đ");
    expect(calls()).toHaveLength(2);
  });

  it("the reason changes the amount", async () => {
    const { user } = await open();
    await loaded();
    await user.selectOptions(reason(), "DEFECTIVE");
    for (const name of ["Áo thun (Đỏ)", "Áo thun (Xanh)"]) {
      await user.click(plus(name));
      await user.click(plus(name));
    }
    await waitFor(() =>
      expect(live()).toHaveTextContent("Trong đó có 32.000đ phí vận chuyển."),
    );
    await user.selectOptions(reason(), "CHANGED_MIND");
    await waitFor(() =>
      expect(live()).toHaveTextContent("Chưa gồm phí vận chuyển."),
    );
    const last = contents().at(-1);
    expect(last).toMatchObject({
      claim: {
        reason: "CHANGED_MIND",
        lines: [
          { orderItemId: "i1", quantity: 2 },
          { orderItemId: "i2", quantity: 2 },
        ],
      },
    });
    await user.click(moneyChoice());
    expect(reason()).toHaveValue("");
    expect(screen.queryByTestId("return-lines")).toBeNull();
    expect(amount()).toHaveValue(null);
    expect(live()).toHaveTextContent(
      "Chọn lý do và nhập số tiền để xem số tiền hoàn.",
    );
    expect(dialog()).toHaveTextContent("Tối đa 397.000đ");
    const noteBlock = screen.getByTestId("return-kind-note");
    expect(noteBlock).toHaveTextContent("Không gồm phí vận chuyển.");
    expect(noteBlock).toHaveTextContent(
      "bạn không thể gửi thêm yêu cầu trả hàng",
    );
    expect(moneyChoice().closest("fieldset")).toHaveAccessibleDescription(
      noteBlock.textContent ?? "",
    );
    for (const value of ["NOT_RECEIVED", "DAMAGED", "OTHER"]) {
      await user.selectOptions(reason(), value);
      expect(dialog()).toHaveTextContent("Tối đa 397.000đ");
    }
    await user.click(goodsChoice());
    expect(count()).toHaveValue("0");
  });

  it("a blocked return is explained", async () => {
    world = { ...world, goodsBlocked: true };
    await open();
    await waitFor(() => expect(goodsChoice()).toBeDisabled());
    expect(moneyChoice()).toBeChecked();
    expect(dialog()).toHaveTextContent(BLOCKED_TEXT);
    expect(amount()).toBeInTheDocument();
    expect(dialog()).toHaveTextContent("Tối đa 397.000đ");
    expect(screen.queryByTestId("return-lines")).toBeNull();
    expect(await violations(document.body)).toEqual([]);
  });

  it.each(["a rejected claim", "a goodwill refund"])(
    "offers both kinds after %s",
    async () => {
      render(tree(["r1"]));
      await setupUser().click(opener());
      await loaded();
      expect(goodsChoice()).toBeEnabled();
      expect(moneyChoice()).toBeEnabled();
      expect(dialog()).not.toHaveTextContent(BLOCKED_TEXT);
    },
  );

  it("every line can be reached and told apart", async () => {
    window.innerWidth = 375;
    const lines = Array.from({ length: 20 }, (_, i) =>
      item(`i${i}`, {
        title: i < 2 ? "Áo thun" : `Món ${i}`,
        variantName: i === 1 ? "Xanh" : "Đỏ",
        bundleId: i === 2 ? "b1" : "",
      }),
    );
    world.left = Object.fromEntries(
      lines.map((l, i) => [l.id, i === 3 ? 0 : 2]),
    );
    const { user } = await open(lines);
    await loaded();
    expect(screen.getAllByRole("spinbutton")).toHaveLength(19);
    expect(count("Áo thun (Đỏ)")).toBeInTheDocument();
    expect(count("Áo thun (Xanh)")).toBeInTheDocument();
    expect(count("Món 2 (Đỏ · Combo)")).toBeInTheDocument();
    expect(
      screen.queryByRole("spinbutton", { name: "Số lượng Món 3 (Đỏ)" }),
    ).toBeNull();
    for (let i = 0; i < 200 && document.activeElement !== submit(); i++) {
      await user.tab();
    }
    expect(submit()).toHaveFocus();
    expect(await violations(document.body)).toEqual([]);
  }, 20_000);

  it("one content has one key", async () => {
    vi.mocked(createReturnRequestAction).mockResolvedValue({
      ok: false,
      error: "x",
      unknown: true,
    });
    const { user } = await open();
    await fill(user);
    await user.click(submit());
    await waitFor(() => expect(calls()).toHaveLength(1));
    await user.type(note(), "thêm");
    await user.click(submit());
    await waitFor(() => expect(calls()).toHaveLength(2));
    await user.click(plus());
    await quoted();
    await user.click(submit());
    await waitFor(() => expect(calls()).toHaveLength(3));
    expect(keys()[1]).toBe(keys()[0]);
    expect(keys()[2]).not.toBe(keys()[0]);

    await user.click(
      within(dialog())
        .getAllByRole("button", { name: "Đóng" })
        .at(-1) as Element,
    );
    await user.click(opener());
    await loaded();
    expect(count()).toHaveValue("2");
    expect(reason()).toHaveValue("DEFECTIVE");
    expect(note()).toHaveValue("thêm");
    expect(dialog()).toHaveTextContent(UNKNOWN_TEXT);
    await quoted();
    await user.click(submit());
    await waitFor(() => expect(calls()).toHaveLength(4));
    expect(keys()[3]).toBe(keys()[2]);
  });

  it("a lost request that is already counted can be sent again", async () => {
    vi.mocked(quoteUndoAction).mockImplementation(async (ask) => {
      if (ask.ask !== "newReturn") return ok();
      const { claim } = ask;
      const over =
        claim.kind === "GOODS"
          ? claim.lines.some(
              (l) => l.quantity > (world.left[l.orderItemId] ?? 0),
            )
          : claim.amount > world.claimLimit;
      return over ? { status: "refused", error: "đã giữ hết" } : priced(ask);
    });
    const arrive = (next: Partial<World>) => async () => {
      world = { ...world, ...next };
      throw new Error("offline");
    };
    const reopen = async (user: ReturnType<typeof setupUser>) => {
      await user.click(
        within(dialog())
          .getAllByRole("button", { name: "Đóng" })
          .at(-1) as Element,
      );
      await user.click(opener());
    };
    const repeat = async (user: ReturnType<typeof setupUser>, n: number) => {
      await waitFor(() => expect(submit()).toBeEnabled());
      expect(dialog()).toHaveTextContent(UNKNOWN_TEXT);
      await user.click(submit());
      await waitFor(() => expect(calls()).toHaveLength(n));
      expect(calls()[n - 1]?.[1]).toEqual(calls()[n - 2]?.[1]);
      expect(keys()[n - 1]).toBe(keys()[n - 2]);
    };

    world.left = { i1: 1, i2: 0 };
    vi.mocked(createReturnRequestAction).mockImplementationOnce(
      arrive({ left: { i1: 0, i2: 0 } }),
    );
    const { user, unmount } = await open();
    await loaded();
    await user.selectOptions(reason(), "DEFECTIVE");
    await quoted();
    await user.click(submit());
    await waitFor(() => expect(dialog()).toHaveTextContent(UNKNOWN_TEXT));
    await reopen(user);
    await waitFor(() => expect(dialog()).toHaveTextContent("đã giữ hết"));
    await repeat(user, 2);
    unmount();

    world = { left: { i1: 2, i2: 2 }, claimLimit: 397000, goodsBlocked: false };
    vi.mocked(createReturnRequestAction).mockImplementationOnce(
      arrive({ claimLimit: 0 }),
    );
    const second = await open();
    await loaded();
    await second.user.click(moneyChoice());
    await second.user.selectOptions(reason(), "NOT_RECEIVED");
    await second.user.type(amount(), "397000");
    await quoted();
    await second.user.click(submit());
    await waitFor(() => expect(dialog()).toHaveTextContent(UNKNOWN_TEXT));
    await reopen(second.user);
    await waitFor(() =>
      expect(dialog()).toHaveTextContent(
        "Không còn tiền hàng nào có thể hoàn.",
      ),
    );
    await repeat(second.user, 4);
  });

  it("a later answer chooses no unit by itself", async () => {
    world.left = { i1: 1, i2: 1 };
    vi.mocked(createReturnRequestAction).mockImplementation(async () => {
      world.left = { i1: 0, i2: 1 };
      return { ok: false, error: "đã có người giữ" };
    });
    const { user } = await open();
    await fill(user);
    await user.click(submit());
    await waitFor(() => expect(leftAsks()).toHaveLength(2));
    await waitFor(() =>
      expect(count()).toHaveAttribute("aria-invalid", "true"),
    );
    expect(count("Áo thun (Xanh)")).toHaveValue("0");
  });

  it("a request that arrived is not sent again", async () => {
    vi.mocked(createReturnRequestAction).mockResolvedValueOnce({
      ok: false,
      error: "x",
      unknown: true,
    });
    const { user, rerender } = await open();
    await fill(user);
    await user.click(submit());
    await waitFor(() => expect(dialog()).toHaveTextContent(UNKNOWN_TEXT));
    rerender(tree(["r1"]));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(toast.success).toHaveBeenCalledWith("Đã gửi yêu cầu.");
    await user.click(opener());
    await fill(user);
    await user.click(submit());
    await waitFor(() => expect(calls()).toHaveLength(2));
    expect(keys()[1]).not.toBe(keys()[0]);

    vi.mocked(createReturnRequestAction)
      .mockResolvedValueOnce({ ok: false, error: "x", unknown: true })
      .mockResolvedValueOnce({ ok: true, repeated: true });
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    await user.click(opener());
    await fill(user);
    await user.click(submit());
    await waitFor(() => expect(dialog()).toHaveTextContent(UNKNOWN_TEXT));
    await user.click(submit());
    await waitFor(() =>
      expect(toast.success).toHaveBeenLastCalledWith(SENT_BEFORE),
    );
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(keys()[3]).toBe(keys()[2]);
    await user.click(opener());
    await fill(user);
    await user.click(submit());
    await waitFor(() => expect(calls()).toHaveLength(5));
    expect(keys()[4]).not.toBe(keys()[3]);
  });

  it("no answer is not a failure", async () => {
    vi.mocked(createReturnRequestAction)
      .mockResolvedValueOnce({ ok: false, error: "x", unknown: true })
      .mockRejectedValueOnce(new Error("offline"))
      .mockResolvedValueOnce({ ok: false, error: "đã bị từ chối" });
    const { user } = await open();
    await fill(user);
    for (const n of [1, 2]) {
      await user.click(submit());
      await waitFor(() => expect(calls()).toHaveLength(n));
      await waitFor(() => expect(submit()).toBeEnabled());
      expect(dialog()).toHaveTextContent(UNKNOWN_TEXT);
      expect(toast.error).not.toHaveBeenCalled();
      expect(toast.success).not.toHaveBeenCalled();
      expect(count()).toHaveValue("1");
    }
    await user.click(submit());
    await waitFor(() =>
      expect(toast.error).toHaveBeenCalledWith("đã bị từ chối"),
    );
    expect(dialog()).not.toHaveTextContent(UNKNOWN_TEXT);
    expect(new Set(keys()).size).toBe(1);
  });
});
