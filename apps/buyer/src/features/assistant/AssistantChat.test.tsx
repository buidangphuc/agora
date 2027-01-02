import {
  act,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import type { AnchorHTMLAttributes, ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { trackAiInteraction } from "@/lib/analytics/ai";
import { trackEcommerce } from "@fe-platform/analytics";
import { AssistantChat } from "./AssistantChat";
import {
  askAssistantAction,
  buyNowFromAssistantAction,
  recordAssistantFeedbackAction,
} from "./actions";

vi.mock("./actions", () => ({
  askAssistantAction: vi.fn(),
  recordAssistantFeedbackAction: vi.fn(),
  buyNowFromAssistantAction: vi.fn(),
}));
const push = vi.fn();
vi.mock("next/navigation", () => ({
  unstable_rethrow: () => {},
  useRouter: () => ({ push }),
}));
vi.mock("@/lib/analytics/ai", () => ({ trackAiInteraction: vi.fn() }));
vi.mock("@fe-platform/analytics", () => ({ trackEcommerce: vi.fn() }));
vi.mock("next/link", () => ({
  default: ({
    href,
    children,
    onClick,
    ...rest
  }: AnchorHTMLAttributes<HTMLAnchorElement> & {
    href: string;
    children?: ReactNode;
  }) => (
    <a
      href={href}
      {...rest}
      onClick={(e) => {
        e.preventDefault();
        onClick?.(e);
      }}
    >
      {children}
    </a>
  ),
}));

const APOLOGY =
  "Xin lỗi, trợ lý AI đang tạm thời không phản hồi. Vui lòng thử lại.";

function events(action?: string) {
  return vi
    .mocked(trackAiInteraction)
    .mock.calls.map(([surface, a, listingId, provenance]) => ({
      surface,
      action: a,
      listingId,
      provenance,
    }))
    .filter((e) => action === undefined || e.action === action);
}

function card(id: string, title: string) {
  return {
    listingId: id,
    title,
    price: 1000,
    currency: "VND",
    imageUrl: "http://img/x.png",
    discountRate: 0,
    ratingText: "4.5",
  };
}

function reply(
  cards: ReturnType<typeof card>[],
  text = "Đây là gợi ý",
  extra: {
    requestId?: string;
    modelVersion?: string;
    suggestedFollowups?: string[];
  } = {},
) {
  return {
    ok: true as const,
    message: "",
    reply: {
      replyText: text,
      productCards: cards,
      suggestedFollowups: extra.suggestedFollowups ?? [],
      requestId: extra.requestId ?? "",
      modelVersion: extra.modelVersion ?? "",
    },
  };
}

function impressionItems() {
  return vi
    .mocked(trackEcommerce)
    .mock.calls.filter(([name]) => name === "view_item_list")
    .flatMap(([, params]) => params?.items ?? []);
}

function clickedItems() {
  return vi
    .mocked(trackEcommerce)
    .mock.calls.filter(([name]) => name === "select_item")
    .map(([, params]) => params?.items);
}

async function ask(text: string) {
  fireEvent.change(screen.getByPlaceholderText(/Nhập câu hỏi/), {
    target: { value: text },
  });
  fireEvent.click(screen.getByRole("button", { name: /Gửi/ }));
}

let now = 1_000_000;
beforeEach(() => {
  vi.clearAllMocks();
  now = 1_000_000;
  vi.spyOn(Date, "now").mockImplementation(() => {
    now += 1000;
    return now;
  });
  vi.stubGlobal("fetch", vi.fn().mockResolvedValue({ ok: false, body: null }));
});
afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("AssistantChatView ai_interaction", () => {
  it("emits nothing for the greeting alone", () => {
    render(<AssistantChat />);
    expect(events()).toEqual([]);
  });

  // Scenarios: A reply with product cards reports shown once; Two replies report two shown events
  it("reports shown once per reply with cards", async () => {
    vi.mocked(askAssistantAction)
      .mockResolvedValueOnce(
        reply([card("lst_1", "Tai nghe A"), card("lst_2", "Tai nghe B")]),
      )
      .mockResolvedValueOnce(reply([card("lst_3", "Laptop C")]));
    render(<AssistantChat />);

    await ask("tai nghe");
    await screen.findByText("Tai nghe A");
    await waitFor(() => expect(events("shown")).toHaveLength(1));
    expect(events("shown")[0]).toMatchObject({
      surface: "assistant",
      action: "shown",
      listingId: undefined,
    });

    // Re-render (typing in the input) does not re-report.
    fireEvent.change(screen.getByPlaceholderText(/Nhập câu hỏi/), {
      target: { value: "abc" },
    });
    fireEvent.change(screen.getByPlaceholderText(/Nhập câu hỏi/), {
      target: { value: "abcd" },
    });
    expect(events("shown")).toHaveLength(1);

    // Second reply with cards: exactly one more, first reply not re-reported.
    await ask("laptop");
    await screen.findByText("Laptop C");
    await waitFor(() => expect(events("shown")).toHaveLength(2));
    expect(events()).toHaveLength(2);
  });

  // Scenario: A reply without cards reports nothing
  it("reports nothing without cards", async () => {
    vi.mocked(askAssistantAction)
      .mockResolvedValueOnce(reply([], "Chỉ có chữ"))
      .mockResolvedValueOnce({
        ok: false,
        message: "",
      } as never);
    render(<AssistantChat />);

    await ask("xin chào");
    await screen.findByText("Chỉ có chữ");
    await ask("lỗi nhé");
    await screen.findByText(APOLOGY);
    expect(events()).toEqual([]);
    expect(impressionItems()).toEqual([]);
  });

  // Scenario: Clicking a product card reports accepted with the listing
  it("reports accepted with the card listing", async () => {
    vi.mocked(askAssistantAction).mockResolvedValue(
      reply([card("lst_9", "Sản phẩm 9")]),
    );
    render(<AssistantChat />);
    await ask("gợi ý");
    await screen.findByText("Sản phẩm 9");
    await waitFor(() => expect(events("shown")).toHaveLength(1));
    expect(events("accepted")).toEqual([]);

    const view = screen.getByRole("link", { name: "Xem Ngay" });
    expect(view).toHaveAttribute("href", "/listing/lst_9");
    fireEvent.click(view);
    expect(events("accepted")).toMatchObject([
      { surface: "assistant", action: "accepted", listingId: "lst_9" },
    ]);

    const buy = screen.getByRole("button", { name: "Mua Ngay" });
    await act(async () => {
      fireEvent.click(buy);
    });
    expect(events("accepted")).toMatchObject([
      { surface: "assistant", action: "accepted", listingId: "lst_9" },
      { surface: "assistant", action: "accepted", listingId: "lst_9" },
    ]);
    // No edited/dismissed exists on this surface.
    expect(events("edited")).toEqual([]);
    expect(events("dismissed")).toEqual([]);
  });
  // Scenarios: One call per question and no stream
  it("asks once and never streams", async () => {
    const fetchMock = vi.fn().mockResolvedValue({ ok: false, body: null });
    vi.stubGlobal("fetch", fetchMock);
    vi.mocked(askAssistantAction).mockResolvedValue(
      reply(
        [card("lst_1", "Tai nghe A"), card("lst_2", "Tai nghe B")],
        "Chỉ một câu trả lời",
      ),
    );
    render(<AssistantChat />);
    await ask("tai nghe dưới 500k");
    await screen.findByText("Chỉ một câu trả lời");
    expect(askAssistantAction).toHaveBeenCalledTimes(1);
    const streamCalls = fetchMock.mock.calls.filter(([url]) =>
      String(url).includes("/api/assistant/stream"),
    );
    expect(streamCalls).toHaveLength(0);
    expect(fetchMock).not.toHaveBeenCalled();
  });

  // Scenario: A card without a rating shows no rating line
  it("hides the rating line when empty", async () => {
    vi.mocked(askAssistantAction).mockResolvedValue(
      reply([{ ...card("lst_1", "Sản phẩm không xếp hạng"), ratingText: "" }]),
    );
    const { container } = render(<AssistantChat />);
    await ask("q");
    await screen.findByText("Sản phẩm không xếp hạng");
    expect(container.textContent).not.toContain("★");
    expect(container.textContent).not.toMatch(/đánh giá/);
    expect(container.textContent).not.toContain("4.5");
  });

  // Scenario: A rated card shows exactly the returned rating text
  it("shows the returned rating text", async () => {
    vi.mocked(askAssistantAction).mockResolvedValue(
      reply([
        { ...card("lst_1", "Có đánh giá"), ratingText: "4.5/5 (12 đánh giá)" },
      ]),
    );
    render(<AssistantChat />);
    await ask("q");
    await screen.findByText("Có đánh giá");
    expect(screen.getByText("4.5/5 (12 đánh giá)")).toBeInTheDocument();
  });

  // Scenario: A failed call shows the apology and no cards
  it("shows the apology on failure", async () => {
    vi.mocked(askAssistantAction).mockResolvedValue({
      ok: false,
      message: "",
    } as never);
    render(<AssistantChat />);
    await ask("q");
    await screen.findByText(APOLOGY);
    expect(screen.queryByRole("link", { name: "Xem Ngay" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Mua Ngay" })).toBeNull();
  });

  // Scenario: A reply without cards is shown as text only
  it("renders a text-only reply", async () => {
    vi.mocked(askAssistantAction).mockResolvedValue(
      reply([], "Mình chưa tra cứu được sản phẩm phù hợp", {
        suggestedFollowups: ["Gợi ý khác", "Xem khuyến mãi"],
      }),
    );
    render(<AssistantChat />);
    await ask("q");
    await screen.findByText("Mình chưa tra cứu được sản phẩm phù hợp");
    expect(screen.queryByRole("link", { name: "Xem Ngay" })).toBeNull();
    expect(screen.getByText("Gợi ý khác")).toBeInTheDocument();
    expect(screen.getByText("Xem khuyến mãi")).toBeInTheDocument();
  });

  // Scenario: Card impressions carry the placement and the request id
  it("cards report impressions with provenance", async () => {
    vi.mocked(askAssistantAction).mockResolvedValue(
      reply(
        [card("lst_1", "Tai nghe A"), card("lst_2", "Tai nghe B")],
        "Gợi ý",
        {
          requestId: "r1",
          modelVersion: "mock:v1|search-v2",
        },
      ),
    );
    render(<AssistantChat />);
    await ask("q");
    await screen.findByText("Tai nghe A");
    await waitFor(() => expect(impressionItems()).toHaveLength(2));
    const items = impressionItems();
    for (const it of items) {
      expect(it.itemListId).toBe("assistant.suggestions");
      expect(it.placementId).toBe("assistant.suggestions");
      expect(it.impressionId).toBe("r1");
      expect(it.modelVersion).toBe("mock:v1|search-v2");
    }
    expect(items.map((i) => i.index).sort()).toEqual([1, 2]);
  });

  // Scenario: A reply without a request id sends no impression id
  it("omits empty provenance", async () => {
    vi.mocked(askAssistantAction).mockResolvedValue(
      reply([card("lst_1", "Tai nghe A")], "Gợi ý", {
        requestId: "",
        modelVersion: "",
      }),
    );
    render(<AssistantChat />);
    await ask("q");
    await screen.findByText("Tai nghe A");
    await waitFor(() => expect(impressionItems()).toHaveLength(1));
    expect(impressionItems()[0].impressionId).toBeUndefined();
    expect(impressionItems()[0].modelVersion).toBeUndefined();
  });

  // Scenario: The assistant accepted click reuses the reply provenance
  it("accepted carries reply provenance", async () => {
    vi.mocked(askAssistantAction).mockResolvedValue(
      reply([card("lst_9", "Sản phẩm 9")], "Gợi ý", {
        requestId: "r1",
        modelVersion: "mock:v1",
      }),
    );
    render(<AssistantChat />);
    await ask("q");
    await screen.findByText("Sản phẩm 9");
    await waitFor(() => expect(events("shown")).toHaveLength(1));
    const prov = { requestId: "r1", modelVersion: "mock:v1" };
    expect(events("shown")[0].provenance).toEqual(prov);
    fireEvent.click(screen.getByRole("link", { name: "Xem Ngay" }));
    expect(events("accepted")).toEqual([
      {
        surface: "assistant",
        action: "accepted",
        listingId: "lst_9",
        provenance: prov,
      },
    ]);
  });
});

function setConsent(a: 0 | 1 | null) {
  document.cookie =
    a === null
      ? "agora_consent=; Path=/; Max-Age=0"
      : `agora_consent=v=1&a=${a}&m=0&p=0&ts=1; Path=/`;
}

const UP = /^Hữu ích$/;
const DOWN = /^Không hữu ích$/;

function ups() {
  return screen.queryAllByRole("button", { name: UP });
}
function downs() {
  return screen.queryAllByRole("button", { name: DOWN });
}
function feedbackCalls() {
  return vi.mocked(recordAssistantFeedbackAction).mock.calls;
}

async function askAndWait(text: string, shown: string) {
  await ask(text);
  await screen.findByText(shown);
}

function deferred<T>() {
  let resolve!: (v: T) => void;
  const promise = new Promise<T>((r) => {
    resolve = r;
  });
  return { promise, resolve };
}

describe("AssistantChatView card click", () => {
  it("each click on a card sends one select_item with the placement, position and reply id", async () => {
    vi.mocked(askAssistantAction).mockResolvedValue(
      reply(
        [card("lst_1", "Tai nghe A"), card("lst_2", "Tai nghe B")],
        "Gợi ý",
        { requestId: "r1", modelVersion: "mock:v1" },
      ),
    );
    render(<AssistantChat />);
    await ask("q");
    await screen.findByText("Tai nghe B");
    expect(clickedItems()).toEqual([]);

    const clicked = {
      itemId: "lst_2",
      index: 2,
      itemListId: "assistant.suggestions",
      placementId: "assistant.suggestions",
      impressionId: "r1",
      modelVersion: "mock:v1",
    };
    fireEvent.click(screen.getAllByRole("link", { name: "Xem Ngay" })[1]);
    expect(clickedItems()).toEqual([[clicked]]);
    await act(async () => {
      fireEvent.click(screen.getAllByRole("button", { name: "Mua Ngay" })[1]);
    });
    expect(clickedItems()).toEqual([[clicked], [clicked]]);
  });

  it("a click on a card of a reply without an id carries no reply id", async () => {
    vi.mocked(askAssistantAction).mockResolvedValue(
      reply([card("lst_1", "Tai nghe A")], "Gợi ý", {
        requestId: "",
        modelVersion: "",
      }),
    );
    render(<AssistantChat />);
    await ask("q");
    await screen.findByText("Tai nghe A");
    fireEvent.click(screen.getByRole("link", { name: "Xem Ngay" }));
    expect(clickedItems()).toEqual([
      [
        {
          itemId: "lst_1",
          index: 1,
          itemListId: "assistant.suggestions",
          placementId: "assistant.suggestions",
        },
      ],
    ]);
  });
});

describe("AssistantChatView buyer feedback", () => {
  beforeEach(() => {
    setConsent(1);
    vi.mocked(recordAssistantFeedbackAction).mockReset();
    vi.mocked(recordAssistantFeedbackAction).mockResolvedValue({ ok: true });
    vi.mocked(askAssistantAction).mockReset();
    vi.mocked(askAssistantAction).mockResolvedValue(
      reply([], "Trả lời 1", { requestId: "req-1" }),
    );
  });
  afterEach(() => {
    setConsent(null);
  });

  // Scenario: A consenting signed-in buyer sees the buttons
  it("shows thumbs to a consenting buyer", async () => {
    render(<AssistantChat signedIn />);
    await askAndWait("q", "Trả lời 1");
    expect(ups()).toHaveLength(1);
    expect(downs()).toHaveLength(1);
    expect(ups()[0]).toBeEnabled();
    expect(downs()[0]).toBeEnabled();
    expect(ups()[0]).toHaveAttribute("aria-pressed", "false");
    expect(downs()[0]).toHaveAttribute("aria-pressed", "false");
  });

  // Scenario: Thumbs up sends the reply id and helpful true
  it("sends helpful true for thumbs up", async () => {
    render(<AssistantChat signedIn />);
    await askAndWait("q", "Trả lời 1");
    fireEvent.click(ups()[0]);
    await waitFor(() => expect(feedbackCalls()).toEqual([["req-1", true]]));
    await waitFor(() =>
      expect(ups()[0]).toHaveAttribute("aria-pressed", "true"),
    );
  });

  it("sends thumbs down with the impression id of the reply cards", async () => {
    vi.mocked(askAssistantAction).mockResolvedValue(
      reply([card("lst_1", "Tai nghe A")], "Trả lời 1", { requestId: "req-7" }),
    );
    render(<AssistantChat signedIn />);
    await askAndWait("q", "Trả lời 1");
    await waitFor(() => expect(impressionItems()).toHaveLength(1));
    fireEvent.click(downs()[0]);
    await waitFor(() =>
      expect(feedbackCalls()).toEqual([
        [impressionItems()[0].impressionId, false],
      ]),
    );
  });

  // Scenario: Changing the vote sends the opposite value once
  it("changes the vote", async () => {
    render(<AssistantChat signedIn />);
    await askAndWait("q", "Trả lời 1");
    fireEvent.click(ups()[0]);
    await waitFor(() => expect(feedbackCalls()).toHaveLength(1));
    await waitFor(() =>
      expect(ups()[0]).toHaveAttribute("aria-pressed", "true"),
    );
    fireEvent.click(downs()[0]);
    await waitFor(() => expect(feedbackCalls()).toHaveLength(2));
    expect(feedbackCalls()[1]).toEqual(["req-1", false]);
    await waitFor(() =>
      expect(downs()[0]).toHaveAttribute("aria-pressed", "true"),
    );
    expect(ups()[0]).toHaveAttribute("aria-pressed", "false");
  });

  // Scenario: Clicking the selected button again sends nothing
  it("ignores a repeated click", async () => {
    render(<AssistantChat signedIn />);
    await askAndWait("q", "Trả lời 1");
    fireEvent.click(ups()[0]);
    await waitFor(() =>
      expect(ups()[0]).toHaveAttribute("aria-pressed", "true"),
    );
    fireEvent.click(ups()[0]);
    expect(feedbackCalls()).toHaveLength(1);
    expect(ups()[0]).toHaveAttribute("aria-pressed", "true");
  });

  // Scenario: Two replies are voted independently
  it("votes replies independently", async () => {
    vi.mocked(askAssistantAction)
      .mockResolvedValueOnce(reply([], "Trả lời 1", { requestId: "req-1" }))
      .mockResolvedValueOnce(reply([], "Trả lời 2", { requestId: "req-2" }));
    render(<AssistantChat signedIn />);
    await askAndWait("a", "Trả lời 1");
    await askAndWait("b", "Trả lời 2");
    expect(ups()).toHaveLength(2);
    fireEvent.click(ups()[0]);
    fireEvent.click(downs()[1]);
    await waitFor(() => expect(feedbackCalls()).toHaveLength(2));
    expect(feedbackCalls()).toEqual(
      expect.arrayContaining([
        ["req-1", true],
        ["req-2", false],
      ]),
    );
    await waitFor(() => {
      expect(ups()[0]).toHaveAttribute("aria-pressed", "true");
      expect(downs()[0]).toHaveAttribute("aria-pressed", "false");
      expect(ups()[1]).toHaveAttribute("aria-pressed", "false");
      expect(downs()[1]).toHaveAttribute("aria-pressed", "true");
    });
  });

  // Scenario: Without analytics consent nothing is rendered or sent
  it("hides thumbs without consent", async () => {
    for (const c of [0, null] as const) {
      setConsent(c);
      const { unmount } = render(<AssistantChat signedIn />);
      await askAndWait("q", "Trả lời 1");
      expect(ups()).toHaveLength(0);
      expect(downs()).toHaveLength(0);
      expect(feedbackCalls()).toHaveLength(0);
      unmount();
    }
  });

  // Scenario: Consent withdrawn after render sends nothing
  it("rechecks consent at click", async () => {
    render(<AssistantChat signedIn />);
    await askAndWait("q", "Trả lời 1");
    expect(ups()).toHaveLength(1);
    setConsent(0);
    fireEvent.click(ups()[0]);
    expect(feedbackCalls()).toHaveLength(0);
    await waitFor(() => expect(ups()).toHaveLength(0));
    expect(downs()).toHaveLength(0);
  });

  // Scenario: A guest sees no buttons
  it("hides thumbs from a guest", async () => {
    render(<AssistantChat signedIn={false} />);
    await askAndWait("q", "Trả lời 1");
    expect(ups()).toHaveLength(0);
    expect(downs()).toHaveLength(0);
    expect(feedbackCalls()).toHaveLength(0);
  });

  // Scenario: A reply without a request id has no buttons
  it("no thumbs without a request id", async () => {
    vi.mocked(askAssistantAction)
      .mockResolvedValueOnce(reply([], "Không có id", { requestId: "" }))
      .mockResolvedValueOnce({ ok: false, message: "" } as never);
    render(<AssistantChat signedIn />);
    expect(ups()).toHaveLength(0);
    await askAndWait("a", "Không có id");
    await ask("b");
    await screen.findByText(APOLOGY);
    expect(ups()).toHaveLength(0);
    expect(downs()).toHaveLength(0);
  });

  // Scenario: A response with stored false is treated as success
  it("stored false keeps the vote", async () => {
    vi.mocked(recordAssistantFeedbackAction).mockResolvedValue({ ok: true });
    render(<AssistantChat signedIn />);
    await askAndWait("q", "Trả lời 1");
    const before = document.body.textContent;
    fireEvent.click(ups()[0]);
    await waitFor(() => expect(feedbackCalls()).toHaveLength(1));
    await waitFor(() =>
      expect(ups()[0]).toHaveAttribute("aria-pressed", "true"),
    );
    expect(screen.queryByRole("alert")).toBeNull();
    expect(document.body.textContent).toBe(before);
  });

  // Scenario: A failed vote is silent and rolls back
  it("fails silently and rolls back", async () => {
    vi.mocked(recordAssistantFeedbackAction).mockResolvedValue({ ok: false });
    render(<AssistantChat signedIn />);
    await askAndWait("q", "Trả lời 1");
    const before = document.body.textContent;
    fireEvent.click(ups()[0]);
    await waitFor(() => expect(feedbackCalls()).toHaveLength(1));
    await waitFor(() =>
      expect(ups()[0]).toHaveAttribute("aria-pressed", "false"),
    );
    expect(screen.queryByRole("alert")).toBeNull();
    expect(document.body.textContent).toBe(before);
  });

  // Scenario: A failed vote is silent and rolls back (thrown error)
  it("fails silently and rolls back when the action throws", async () => {
    vi.mocked(recordAssistantFeedbackAction).mockRejectedValue(
      new Error("boom"),
    );
    render(<AssistantChat signedIn />);
    await askAndWait("q", "Trả lời 1");
    const before = document.body.textContent;
    fireEvent.click(ups()[0]);
    await waitFor(() => expect(feedbackCalls()).toHaveLength(1));
    await waitFor(() =>
      expect(ups()[0]).toHaveAttribute("aria-pressed", "false"),
    );
    expect(screen.queryByRole("alert")).toBeNull();
    expect(document.body.textContent).toBe(before);
  });

  // Scenario: A failed change keeps the earlier vote
  it("a failed change keeps the earlier vote", async () => {
    vi.mocked(recordAssistantFeedbackAction)
      .mockResolvedValueOnce({ ok: true })
      .mockResolvedValueOnce({ ok: false });
    render(<AssistantChat signedIn />);
    await askAndWait("q", "Trả lời 1");
    fireEvent.click(ups()[0]);
    await waitFor(() =>
      expect(ups()[0]).toHaveAttribute("aria-pressed", "true"),
    );
    fireEvent.click(downs()[0]);
    await waitFor(() => expect(feedbackCalls()).toHaveLength(2));
    await waitFor(() =>
      expect(downs()[0]).toHaveAttribute("aria-pressed", "false"),
    );
    expect(ups()[0]).toHaveAttribute("aria-pressed", "true");
    expect(screen.queryByRole("alert")).toBeNull();
  });

  // Scenario: A second click while a vote is in flight is ignored
  it("ignores clicks while in flight", async () => {
    const d = deferred<{ ok: boolean }>();
    vi.mocked(recordAssistantFeedbackAction).mockReturnValue(d.promise);
    render(<AssistantChat signedIn />);
    await askAndWait("q", "Trả lời 1");
    fireEvent.click(ups()[0]);
    fireEvent.click(downs()[0]);
    expect(feedbackCalls()).toEqual([["req-1", true]]);
    d.resolve({ ok: true });
    await waitFor(() =>
      expect(ups()[0]).toHaveAttribute("aria-pressed", "true"),
    );
    expect(feedbackCalls()).toHaveLength(1);
  });

  // Scenario: Voting never blocks the chat
  it("vote does not block chat", async () => {
    const d = deferred<{ ok: boolean }>();
    vi.mocked(recordAssistantFeedbackAction).mockReturnValue(d.promise);
    render(<AssistantChat signedIn />);
    await askAndWait("q", "Trả lời 1");
    fireEvent.click(ups()[0]);
    expect(screen.getByPlaceholderText(/Nhập câu hỏi/)).toBeEnabled();
    vi.mocked(askAssistantAction).mockClear();
    await ask("câu hai");
    await waitFor(() => expect(askAssistantAction).toHaveBeenCalledTimes(1));
    expect(screen.getByPlaceholderText(/Nhập câu hỏi/)).toBeEnabled();
    d.resolve({ ok: true });
  });
});

describe("AssistantChat buy now", () => {
  beforeEach(() => {
    vi.mocked(askAssistantAction).mockResolvedValue(
      reply([card("lst_1", "Tai nghe A")], "Gợi ý"),
    );
    vi.mocked(buyNowFromAssistantAction).mockResolvedValue({
      ok: true,
      itemId: "line 7",
      title: "Tai nghe A",
      price: 1000,
      categoryId: "audio",
    });
  });

  async function clickBuy() {
    render(<AssistantChat />);
    await ask("q");
    const buy = await screen.findByRole("button", { name: "Mua Ngay" });
    await act(async () => {
      fireEvent.click(buy);
    });
    return buy;
  }

  const tracked = (name: string) =>
    vi.mocked(trackEcommerce).mock.calls.filter(([n]) => n === name);

  it("buys one unit of the card and opens the checkout of that line", async () => {
    await clickBuy();
    expect(buyNowFromAssistantAction).toHaveBeenCalledWith("lst_1");
    expect(push).toHaveBeenCalledWith("/checkout?items=line%207");
    expect(tracked("add_to_cart")).toEqual([
      [
        "add_to_cart",
        {
          currency: "VND",
          value: 1000,
          items: [
            {
              itemId: "lst_1",
              itemName: "Tai nghe A",
              price: 1000,
              quantity: 1,
              itemCategory: "audio",
            },
          ],
        },
      ],
    ]);
  });

  it("sends a guest to the login and back to the listing", async () => {
    vi.mocked(buyNowFromAssistantAction).mockResolvedValue({
      ok: false,
      guest: true,
    });
    await clickBuy();
    expect(push).toHaveBeenCalledWith("/login?returnUrl=%2Flisting%2Flst_1");
    expect(tracked("add_to_cart")).toEqual([]);
  });

  it("opens the listing when the buyer has to choose there", async () => {
    vi.mocked(buyNowFromAssistantAction).mockResolvedValue({
      ok: false,
      openListing: true,
    });
    await clickBuy();
    expect(push).toHaveBeenCalledWith("/listing/lst_1");
    expect(tracked("add_to_cart")).toEqual([]);
  });

  it("shows the refusal on the card and stays", async () => {
    vi.mocked(buyNowFromAssistantAction).mockResolvedValue({
      ok: false,
      error: "Sản phẩm không còn được bán.",
    });
    await clickBuy();
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Sản phẩm không còn được bán.",
    );
    expect(push).not.toHaveBeenCalled();
    expect(tracked("add_to_cart")).toEqual([]);
  });

  it("shows a failure when the call throws", async () => {
    vi.mocked(buyNowFromAssistantAction).mockRejectedValue(new Error("down"));
    await clickBuy();
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Có lỗi xảy ra. Vui lòng tải lại trang và thử lại.",
    );
    expect(push).not.toHaveBeenCalled();
  });

  it("ignores a second click while it runs", async () => {
    vi.mocked(buyNowFromAssistantAction).mockReturnValue(new Promise(() => {}));
    const buy = await clickBuy();
    fireEvent.click(buy);
    expect(buyNowFromAssistantAction).toHaveBeenCalledTimes(1);
    expect(tracked("select_item")).toHaveLength(1);
  });

  it("stays locked while the next page loads", async () => {
    const buy = await clickBuy();
    await act(async () => {
      fireEvent.click(buy);
    });
    expect(buyNowFromAssistantAction).toHaveBeenCalledTimes(1);
    expect(tracked("select_item")).toHaveLength(1);
    expect(tracked("add_to_cart")).toHaveLength(1);
    expect(buy).toHaveAttribute("aria-busy", "true");
  });

  it("can be tried again after a refusal", async () => {
    vi.mocked(buyNowFromAssistantAction).mockResolvedValue({
      ok: false,
      error: "Sản phẩm không còn được bán.",
    });
    const buy = await clickBuy();
    await act(async () => {
      fireEvent.click(buy);
    });
    expect(buyNowFromAssistantAction).toHaveBeenCalledTimes(2);
  });

  it("shows progress on the bought card only", async () => {
    vi.mocked(askAssistantAction).mockResolvedValue(
      reply([card("lst_1", "Tai nghe A"), card("lst_2", "Tai nghe B")]),
    );
    vi.mocked(buyNowFromAssistantAction).mockReturnValue(new Promise(() => {}));
    render(<AssistantChat />);
    await ask("q");
    const [first, second] = await screen.findAllByRole("button", {
      name: "Mua Ngay",
    });
    await act(async () => {
      fireEvent.click(second);
    });
    expect(second).toHaveAttribute("aria-busy", "true");
    expect(first).not.toHaveAttribute("aria-busy");
    expect(first).toHaveAttribute("aria-disabled", "true");
  });
});
