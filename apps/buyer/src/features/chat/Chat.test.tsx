import { violations } from "@fe-platform/ui/testing/axe";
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
import type { ViewChatMessage, ViewChatThread } from "@/lib/gateway/chat";
import { MessageType } from "@fe-platform/contract/platform/chat/v1/chat_pb";
import { Chat } from "./Chat";
import {
  chatCopilotAction,
  fetchOlderMessagesAction,
  fetchThreadMessagesAction,
  listQuickRepliesAction,
  markThreadReadAction,
  searchMessagesAction,
  sendMessageAction,
} from "./actions";

vi.mock("./actions", () => ({
  chatCopilotAction: vi.fn(),
  fetchOlderMessagesAction: vi.fn(),
  fetchThreadMessagesAction: vi.fn(),
  listQuickRepliesAction: vi.fn(),
  markThreadReadAction: vi.fn(),
  searchMessagesAction: vi.fn(),
  sendMessageAction: vi.fn(),
}));
vi.mock("@/lib/analytics/ai", () => ({ trackAiInteraction: vi.fn() }));
vi.mock("next/link", () => ({
  default: ({
    href,
    children,
  }: AnchorHTMLAttributes<HTMLAnchorElement> & {
    href: string;
    children?: ReactNode;
  }) => <a href={href}>{children}</a>,
}));

const SELLER = "seller_1";
const BUYER = "buyer_1";

const thread: ViewChatThread = {
  id: "t1",
  buyerId: BUYER,
  sellerId: SELLER,
  listingId: "lst_7",
  listingTitle: "Điện thoại",
  listingImageUrl: "",
  lastMessageText: "Còn hàng không?",
  lastMessageAt: "",
  unreadCountBuyer: 0,
  unreadCountSeller: 0,
  createdAt: "",
  updatedAt: "",
};

const messages: ViewChatMessage[] = [
  {
    id: "m1",
    threadId: "t1",
    senderId: BUYER,
    senderName: "Khách",
    content: "Còn hàng không?",
    createdAt: "10:00",
    messageType: MessageType.TEXT,
    listingId: "",
    payload: "",
  },
];

function events(action?: string) {
  return vi
    .mocked(trackAiInteraction)
    .mock.calls.map(([surface, a, listingId]) => ({
      surface,
      action: a,
      listingId,
    }))
    .filter((e) => action === undefined || e.action === action);
}

function renderAs(userId: string) {
  return render(
    <Chat
      threads={[thread]}
      activeThread={thread}
      initialMessages={messages}
      currentUserId={userId}
    />,
  );
}

const composer = () =>
  screen.getByPlaceholderText("Nhập nội dung tin nhắn trao đổi...");
const type = (value: string) =>
  fireEvent.change(composer(), { target: { value } });

async function loadSuggestions(replies = ["Gợi ý A", "Gợi ý B", "Gợi ý C"]) {
  vi.mocked(chatCopilotAction).mockResolvedValueOnce({
    ok: true,
    replies,
    requestId: "c1",
    modelVersion: "mock:v1",
  } as never);
  fireEvent.click(screen.getByRole("button", { name: /Gợi ý AI/ }));
  await screen.findByRole("button", { name: replies[0] });
}

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(markThreadReadAction).mockResolvedValue(undefined);
  vi.mocked(fetchThreadMessagesAction).mockResolvedValue({
    messages: [],
    olderCursor: "",
  });
  vi.mocked(listQuickRepliesAction).mockResolvedValue([]);
  vi.mocked(searchMessagesAction).mockResolvedValue([]);
  vi.mocked(sendMessageAction).mockResolvedValue({ ok: true } as never);
});

describe("ChatView chat_copilot ai_interaction", () => {
  // Scenario: Suggestions render and are reported once
  it("reports shown once per copilot load", async () => {
    renderAs(SELLER);
    // Default chips before any load are not an AI result.
    expect(events()).toEqual([]);

    await loadSuggestions();
    await waitFor(() => expect(events("shown")).toHaveLength(1));
    expect(events("shown")[0]).toEqual({
      surface: "chat_copilot",
      action: "shown",
      listingId: "lst_7",
    });

    type("x");
    type("xy");
    expect(events("shown")).toHaveLength(1);
  });

  // Scenario: Inserting a suggestion reports accepted
  it("reports accepted on insert", async () => {
    renderAs(SELLER);
    await loadSuggestions();
    fireEvent.click(screen.getByRole("button", { name: "Gợi ý B" }));
    expect(composer()).toHaveValue("Gợi ý B");
    expect(events("accepted")).toEqual([
      { surface: "chat_copilot", action: "accepted", listingId: "lst_7" },
    ]);
    expect(events("edited")).toEqual([]);
  });

  // Scenario: Changing the inserted suggestion reports edited once
  it("reports edited once and only when changed", async () => {
    renderAs(SELLER);
    await loadSuggestions();
    fireEvent.click(screen.getByRole("button", { name: "Gợi ý A" }));
    type("Gợi ý Aa");
    type("Gợi ý Aab");
    type("Gợi ý Aabc");
    expect(events("edited")).toEqual([
      { surface: "chat_copilot", action: "edited", listingId: "lst_7" },
    ]);
  });

  it("reports edited once and only when changed: sending as-is queues no edited", async () => {
    renderAs(SELLER);
    await loadSuggestions();
    fireEvent.click(screen.getByRole("button", { name: "Gợi ý A" }));
    // Re-typing the identical value is not a change.
    type("Gợi ý A");
    fireEvent.click(screen.getByRole("button", { name: /Gửi/ }));
    await waitFor(() => expect(sendMessageAction).toHaveBeenCalled());
    expect(events("edited")).toEqual([]);
  });

  // Scenario: Inserting a second suggestion reports a second accepted and re-arms edited
  it("second insert re-arms edited", async () => {
    renderAs(SELLER);
    await loadSuggestions();
    fireEvent.click(screen.getByRole("button", { name: "Gợi ý A" }));
    type("Gợi ý A!");
    expect(events("edited")).toHaveLength(1);

    fireEvent.click(screen.getByRole("button", { name: "Gợi ý B" }));
    expect(events("accepted")).toHaveLength(2);
    expect(events("edited")).toHaveLength(1);
    type("Gợi ý B!");
    type("Gợi ý B!!");
    expect(events("accepted")).toHaveLength(2);
    expect(events("edited")).toHaveLength(2);
  });

  // tasks.md 1.3: the armed edited resets on thread switch
  it("thread switch disarms edited", async () => {
    const threadB: ViewChatThread = {
      ...thread,
      id: "t2",
      listingId: "lst_8",
      listingTitle: "Laptop B",
    };
    render(
      <Chat
        threads={[thread, threadB]}
        activeThread={thread}
        initialMessages={messages}
        currentUserId={SELLER}
      />,
    );
    await loadSuggestions();
    fireEvent.click(screen.getByRole("button", { name: "Gợi ý A" }));
    expect(events("accepted")).toHaveLength(1);

    fireEvent.click(screen.getByText(/Laptop B/));
    await waitFor(() =>
      expect(fetchThreadMessagesAction).toHaveBeenCalledWith("t2"),
    );
    await screen.findByRole("button", { name: /Gợi ý AI/ });
    type("Gợi ý A và sửa");
    type("Gợi ý A và sửa nữa");
    expect(events("edited")).toEqual([]);
  });

  // Scenario: No suggestions or a failed load reports nothing
  it("reports nothing for empty or failed copilot", async () => {
    renderAs(SELLER);
    vi.mocked(chatCopilotAction).mockResolvedValueOnce({
      ok: true,
      replies: [],
    });
    fireEvent.click(screen.getByRole("button", { name: /Gợi ý AI/ }));
    await waitFor(() => expect(chatCopilotAction).toHaveBeenCalledTimes(1));
    await screen.findByRole("button", { name: /Gợi ý AI/ });

    vi.mocked(chatCopilotAction).mockResolvedValueOnce({
      ok: false,
      replies: [],
      message: "lỗi",
    });
    fireEvent.click(screen.getByRole("button", { name: /Gợi ý AI/ }));
    await waitFor(() => expect(chatCopilotAction).toHaveBeenCalledTimes(2));
    await screen.findByRole("button", { name: /Gợi ý AI/ });
    expect(events()).toEqual([]);
  });

  // Scenario: Not the owner of the thread, no copilot and no copilot events
  it("buyer quick replies emit nothing", async () => {
    vi.mocked(listQuickRepliesAction).mockResolvedValue(["IN_STOCK"]);
    renderAs(BUYER);
    expect(screen.queryByText(/Gợi ý AI/)).not.toBeInTheDocument();
    fireEvent.click(
      await screen.findByRole("button", {
        name: "Chào bạn, sản phẩm vẫn còn hàng nhé!",
      }),
    );
    expect(composer()).toHaveValue("Chào bạn, sản phẩm vẫn còn hàng nhé!");
    type("Chào bạn, sản phẩm vẫn còn hàng nhé! và thêm");
    expect(events()).toEqual([]);
  });
});

describe("ChatView chat_copilot provenance", () => {
  // Scenario: Copilot events carry the copilot response provenance
  it("copilot events carry provenance", async () => {
    renderAs(SELLER);
    await loadSuggestions();
    await waitFor(() => expect(events("shown")).toHaveLength(1));
    fireEvent.click(screen.getByRole("button", { name: "Gợi ý A" }));
    type("Gợi ý A sửa");
    const calls = vi.mocked(trackAiInteraction).mock.calls;
    const actions = calls.map((c) => c[1]);
    expect(actions).toEqual(["shown", "accepted", "edited"]);
    for (const c of calls) {
      expect(c[3]).toEqual({ requestId: "c1", modelVersion: "mock:v1" });
    }
  });
});

describe("ChatView product of a thread", () => {
  const picture = "https://media.test/listing-images/phone.png";

  function renderThread(over: Partial<ViewChatThread>) {
    const t = { ...thread, ...over };
    return render(
      <Chat
        threads={[t]}
        activeThread={t}
        initialMessages={messages}
        currentUserId={BUYER}
      />,
    );
  }

  it("shows the product picture in the thread list and the header", () => {
    renderThread({ listingImageUrl: picture });
    const pictures = screen.getAllByRole("img", { name: "Điện thoại" });
    expect(pictures).toHaveLength(2);
    for (const img of pictures) expect(img).toHaveAttribute("src", picture);
    expect(screen.queryByText("🏪")).not.toBeInTheDocument();
  });

  it("keeps the shop icon when the product has no picture", () => {
    renderThread({ listingImageUrl: "" });
    expect(screen.queryByRole("img")).not.toBeInTheDocument();
    expect(screen.getAllByText("🏪")).toHaveLength(2);
  });

  it("falls back to the shop icon when the picture does not load", () => {
    renderThread({ listingImageUrl: picture });
    for (const img of screen.getAllByRole("img", { name: "Điện thoại" }))
      fireEvent.error(img);
    expect(screen.getAllByText("🏪")).toHaveLength(2);
  });

  it("shows a listing card without its raw payload", () => {
    const payload = '{"title":"Căn hộ 2PN","price":3200000000}';
    render(
      <Chat
        threads={[thread]}
        activeThread={thread}
        initialMessages={[
          {
            ...(messages[0] as ViewChatMessage),
            messageType: MessageType.LISTING_CARD,
            content: "Xem tin này",
            listingId: "lst_9",
            payload,
          },
        ]}
        currentUserId={BUYER}
      />,
    );
    expect(screen.getByText("Xem tin này").closest("a")).toHaveAttribute(
      "href",
      "/listing/lst_9",
    );
    expect(document.body.textContent).not.toContain("3200000000");
  });
});

describe("ChatView long thread", () => {
  const REFRESH_MS = 4000;

  function numbered(first: number, last: number, threadId = "t1") {
    return Array.from({ length: last - first + 1 }, (_, i) => ({
      ...(messages[0] as ViewChatMessage),
      id: `${threadId}-${first + i}`,
      threadId,
      content: `${threadId} tin ${first + i}`,
    }));
  }

  const shown = () =>
    screen.queryAllByText(/^t\d tin \d+$/).map((el) => el.textContent);
  const contents = (first: number, last: number, threadId = "t1") =>
    numbered(first, last, threadId).map((m) => m.content);
  const olderButton = () =>
    screen.queryByRole("button", { name: "Xem tin nhắn cũ hơn" });

  function pressOlder() {
    fireEvent.click(
      screen.getByRole("button", { name: "Xem tin nhắn cũ hơn" }),
    );
  }

  function chat(
    initialMessages: ViewChatMessage[],
    olderCursor: string,
    threads = [thread],
  ) {
    return (
      <Chat
        threads={threads}
        activeThread={thread}
        initialMessages={initialMessages}
        initialOlderCursor={olderCursor}
        currentUserId={BUYER}
      />
    );
  }

  function olderPage(page: ViewChatMessage[], olderCursor: string) {
    vi.mocked(fetchOlderMessagesAction).mockResolvedValueOnce({
      ok: true,
      messages: page,
      olderCursor,
    });
  }

  async function refreshWith(page: ViewChatMessage[], olderCursor: string) {
    vi.mocked(fetchThreadMessagesAction).mockResolvedValueOnce({
      messages: page,
      olderCursor,
    });
    await act(() => vi.advanceTimersByTimeAsync(REFRESH_MS));
  }

  afterEach(() => vi.useRealTimers());

  it("adds the older page above the loaded messages and drops the button on the last page", async () => {
    render(chat(numbered(11, 60), "2"));
    expect(shown()).toEqual(contents(11, 60));

    olderPage(numbered(1, 12), "");
    pressOlder();
    await waitFor(() => expect(shown()).toEqual(contents(1, 60)));
    expect(fetchOlderMessagesAction).toHaveBeenCalledWith("t1", "2");
    expect(olderButton()).not.toBeInTheDocument();
  });

  it("shows no button when every message is loaded", () => {
    render(chat(numbered(1, 5), ""));
    expect(olderButton()).not.toBeInTheDocument();
  });

  it("goes on to the next page when a page holds only loaded messages", async () => {
    render(chat(numbered(71, 120), "2"));
    olderPage(numbered(71, 120), "3");
    olderPage(numbered(21, 70), "4");
    pressOlder();
    await waitFor(() => expect(shown()).toEqual(contents(21, 120)));
    expect(vi.mocked(fetchOlderMessagesAction).mock.calls).toEqual([
      ["t1", "2"],
      ["t1", "3"],
    ]);
    expect(olderButton()).toBeInTheDocument();
  });

  it("keeps loaded older messages when a refresh brings a new message", async () => {
    vi.useFakeTimers();
    render(chat(numbered(11, 60), "2"));
    olderPage(numbered(1, 10), "");
    await act(async () => pressOlder());
    expect(shown()).toEqual(contents(1, 60));

    await refreshWith(numbered(12, 61), "2");
    expect(shown()).toEqual(contents(1, 61));
    expect(olderButton()).not.toBeInTheDocument();
  });

  it("shows a changed text of a loaded message after a refresh", async () => {
    vi.useFakeTimers();
    render(chat(numbered(1, 3), ""));
    const [first, ...rest] = numbered(1, 3);
    await refreshWith(
      [{ ...(first as ViewChatMessage), content: "t1 tin 99" }, ...rest],
      "",
    );
    expect(shown()).toEqual(["t1 tin 99", ...contents(2, 3)]);
  });

  it("keeps loaded older messages when the page renders again", async () => {
    const { rerender } = render(chat(numbered(11, 60), "2"));
    olderPage(numbered(1, 10), "");
    pressOlder();
    await waitFor(() => expect(shown()).toEqual(contents(1, 60)));

    rerender(chat(numbered(12, 61), "2"));
    expect(shown()).toEqual(contents(1, 61));
  });

  it("replaces the list when the newest page shares no message with it", async () => {
    vi.useFakeTimers();
    render(chat(numbered(1, 10), ""));
    await refreshWith(numbered(61, 110), "2");
    expect(shown()).toEqual(contents(61, 110));
    expect(olderButton()).toBeInTheDocument();
  });

  it("keeps the button and says so when the older page does not load", async () => {
    render(chat(numbered(11, 60), "2"));
    vi.mocked(fetchOlderMessagesAction).mockResolvedValueOnce({ ok: false });
    pressOlder();
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Không tải được tin nhắn cũ hơn. Vui lòng thử lại.",
    );
    expect(shown()).toEqual(contents(11, 60));

    olderPage(numbered(1, 10), "");
    pressOlder();
    await waitFor(() => expect(shown()).toEqual(contents(1, 60)));
    expect(fetchOlderMessagesAction).toHaveBeenLastCalledWith("t1", "2");
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });

  it("drops an older page that arrives after a thread switch", async () => {
    const other = { ...thread, id: "t2", listingTitle: "Laptop B" };
    render(chat(numbered(11, 60), "2", [thread, other]));
    let answer: (page: unknown) => void = () => {};
    vi.mocked(fetchOlderMessagesAction).mockReturnValueOnce(
      new Promise((resolve) => {
        answer = resolve as typeof answer;
      }),
    );
    pressOlder();

    vi.mocked(fetchThreadMessagesAction).mockResolvedValueOnce({
      messages: numbered(11, 60, "t2"),
      olderCursor: "2",
    });
    fireEvent.click(screen.getByText(/Laptop B/));
    await waitFor(() => expect(shown()).toEqual(contents(11, 60, "t2")));

    await act(async () =>
      answer({ ok: true, messages: numbered(1, 10), olderCursor: "" }),
    );
    expect(shown()).toEqual(contents(11, 60, "t2"));
    expect(olderButton()).toBeInTheDocument();
  });

  it("keeps the reading position when older messages are added", async () => {
    vi.useFakeTimers();
    const height = vi
      .spyOn(HTMLElement.prototype, "scrollHeight", "get")
      .mockImplementation(() => shown().length * 10);
    try {
      render(chat(numbered(11, 60), "2"));
      const stream = screen.getByText("t1 tin 11").closest(".overflow-y-auto");
      if (!stream) throw new Error("no message stream");
      expect(stream.scrollTop).toBe(500);

      stream.scrollTop = 20;
      olderPage(numbered(1, 10), "");
      await act(async () => pressOlder());
      expect(shown()).toHaveLength(60);
      expect(stream.scrollTop).toBe(120);

      await refreshWith(numbered(12, 61), "2");
      expect(stream.scrollTop).toBe(610);
    } finally {
      height.mockRestore();
    }
  });
});

describe("Chat live refresh", () => {
  const message = (id: string, content: string, threadId = "t1") => ({
    ...(messages[0] as ViewChatMessage),
    id,
    threadId,
    content,
  });
  const other = { ...thread, id: "t2", listingTitle: "Laptop B" };
  const count = (text: string) => screen.queryAllByText(text).length;

  function deferred<T>() {
    let resolve: (value: T) => void = () => {};
    const promise = new Promise<T>((r) => {
      resolve = r;
    });
    return { promise, resolve };
  }

  function chat(list: ViewChatMessage[]) {
    return (
      <Chat
        threads={[thread, other]}
        activeThread={thread}
        initialMessages={list}
        currentUserId={BUYER}
      />
    );
  }

  async function refreshWith(list: ViewChatMessage[]) {
    vi.mocked(fetchThreadMessagesAction).mockResolvedValueOnce({
      messages: list,
      olderCursor: "",
    });
    await act(() => vi.advanceTimersByTimeAsync(4000));
  }

  async function sendText(value: string) {
    const answer = deferred<{ ok: boolean; messageId?: string }>();
    vi.mocked(sendMessageAction).mockReturnValueOnce(answer.promise as never);
    type(value);
    const form = composer().closest("form");
    if (!form) throw new Error("no composer form");
    await act(async () => {
      fireEvent.submit(form);
    });
    return (result: { ok: boolean; messageId?: string }) =>
      act(async () => answer.resolve(result));
  }

  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => vi.useRealTimers());

  it("keeps a sent message through refreshes until the server copy arrives", async () => {
    const first = message("m1", "tin một");
    render(chat([first]));
    const confirmSend = await sendText("tin của tôi");
    expect(count("tin của tôi")).toBe(1);

    const reply = message("m2", "tin hai");
    await refreshWith([first, reply]);
    expect(count("tin hai")).toBe(1);
    expect(count("tin của tôi")).toBe(1);

    await confirmSend({ ok: true, messageId: "m3" });
    await refreshWith([first, reply]);
    expect(count("tin của tôi")).toBe(1);

    await refreshWith([first, reply, message("m3", "tin của tôi")]);
    expect(count("tin của tôi")).toBe(1);
    await refreshWith([first, reply, message("m3", "đã xóa")]);
    expect(count("tin của tôi")).toBe(0);
  });

  it("shows a message once when its server copy arrives before the confirmation", async () => {
    const first = message("m1", "tin một");
    render(chat([first]));
    const confirmSend = await sendText("tin của tôi");
    await refreshWith([first, message("m2", "tin của tôi")]);
    await confirmSend({ ok: true, messageId: "m2" });
    expect(count("tin của tôi")).toBe(1);
  });

  it("removes a message that could not be sent", async () => {
    render(chat([message("m1", "tin một")]));
    const answerSend = await sendText("tin của tôi");
    await answerSend({ ok: false });
    expect(count("tin của tôi")).toBe(0);
    expect(count("tin một")).toBe(1);
  });

  it("drops a page of the first thread that arrives after a switch", async () => {
    render(chat([message("m1", "tin một")]));
    const late = deferred<never>();
    vi.mocked(fetchThreadMessagesAction).mockReturnValueOnce(late.promise);
    await act(() => vi.advanceTimersByTimeAsync(4000));

    vi.mocked(fetchThreadMessagesAction).mockResolvedValueOnce({
      messages: [message("n1", "tin của B", "t2")],
      olderCursor: "",
    });
    await act(async () => {
      fireEvent.click(screen.getByText(/Laptop B/));
    });
    await act(async () =>
      late.resolve({
        messages: [message("m2", "tin trễ")],
        olderCursor: "",
      } as never),
    );
    expect(count("tin của B")).toBe(1);
    expect(count("tin trễ")).toBe(0);
  });

  it("keeps the open thread when the page renders the first thread again", async () => {
    const { rerender } = render(chat([message("m1", "tin một")]));
    vi.mocked(fetchThreadMessagesAction).mockResolvedValueOnce({
      messages: [message("n1", "tin của B", "t2")],
      olderCursor: "",
    });
    await act(async () => {
      fireEvent.click(screen.getByText(/Laptop B/));
    });
    rerender(chat([message("m1", "tin một"), message("m2", "tin hai")]));
    expect(count("tin của B")).toBe(1);
    expect(count("tin hai")).toBe(0);
  });
});

describe("Chat accessibility", () => {
  it.each([
    ["the buyer", BUYER],
    ["the seller", SELLER],
  ])("the open thread of %s has no axe violations", async (_name, userId) => {
    renderAs(userId);
    expect(await violations(document.body)).toEqual([]);
  });

  it("the thread with loaded suggestions has no axe violations", async () => {
    renderAs(SELLER);
    await loadSuggestions();
    expect(await violations(document.body)).toEqual([]);
  });
});

describe("ChatView copilot and erased messages", () => {
  it("disables the copilot when the other person has no readable message", () => {
    render(
      <Chat
        threads={[thread]}
        activeThread={thread}
        initialMessages={messages.map((m) => ({
          ...m,
          content: "",
          erased: true,
        }))}
        currentUserId={SELLER}
      />,
    );
    expect(screen.getByRole("button", { name: /Gợi ý AI/ })).toBeDisabled();
  });

  it("uses the older readable message when the newest one is erased", async () => {
    render(
      <Chat
        threads={[thread]}
        activeThread={thread}
        initialMessages={[
          ...messages,
          { ...messages[0], id: "m2", content: "", erased: true },
        ]}
        currentUserId={SELLER}
      />,
    );
    await loadSuggestions();
    expect(chatCopilotAction).toHaveBeenCalledWith(
      SELLER,
      "Còn hàng không?",
      "lst_7",
    );
  });

  function expectCopilotOff(
    initialMessages: ViewChatMessage[],
    lastMessageText: string,
  ) {
    const open = { ...thread, lastMessageText };
    render(
      <Chat
        threads={[open]}
        activeThread={open}
        initialMessages={initialMessages}
        currentUserId={SELLER}
      />,
    );
    const button = screen.getByRole("button", { name: /Gợi ý AI/ });
    expect(button).toBeDisabled();
    fireEvent.click(button);
    expect(chatCopilotAction).not.toHaveBeenCalled();
  }

  it("is disabled with no message and an empty preview", () => {
    expectCopilotOff([], "");
  });

  it("is disabled with only the seller's own messages", () => {
    expectCopilotOff([{ ...messages[0], senderId: SELLER }], "Còn hàng không?");
  });
});
