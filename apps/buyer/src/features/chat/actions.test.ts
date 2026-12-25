import { beforeEach, describe, expect, it, vi } from "vitest";

import { chatCopilot } from "@/lib/gateway/ai";
import {
  getOlderMessages,
  getOrCreateThread,
  getThreadMessages,
  markThreadRead,
  sendMessage,
} from "@/lib/gateway/chat";

import {
  chatCopilotAction,
  fetchOlderMessagesAction,
  fetchThreadMessagesAction,
  getOrCreateThreadAction,
  markThreadReadAction,
  sendMessageAction,
} from "./actions";

vi.mock("@/lib/gateway/ai", () => ({ chatCopilot: vi.fn() }));
vi.mock("@/lib/gateway/chat", () => ({
  getOlderMessages: vi.fn(),
  getOrCreateThread: vi.fn(),
  getThreadMessages: vi.fn(),
  markThreadRead: vi.fn(),
  sendMessage: vi.fn(),
}));

const thread = { id: "t1" } as never;

const GENERIC = "Có lỗi xảy ra. Vui lòng tải lại trang và thử lại.";

beforeEach(() => vi.clearAllMocks());

describe("chatCopilotAction", () => {
  it("returns AI quick replies with provenance on success", async () => {
    vi.mocked(chatCopilot).mockResolvedValue({
      quickReplies: ["a", "b"],
      requestId: "c1",
      modelVersion: "mock:v1",
    });
    const res = await chatCopilotAction("s1", "hi", "l1");
    expect(res).toEqual({
      ok: true,
      replies: ["a", "b"],
      requestId: "c1",
      modelVersion: "mock:v1",
    });
  });

  // Scenario: The listing id reaches the copilot call
  it("passes the thread listing", async () => {
    vi.mocked(chatCopilot).mockResolvedValue({
      quickReplies: [],
      requestId: "",
      modelVersion: "",
    });
    await chatCopilotAction("s1", "hi", "lst_7");
    expect(chatCopilot).toHaveBeenCalledTimes(1);
    expect(chatCopilot).toHaveBeenCalledWith("s1", "hi", "lst_7");
  });

  it("returns empty replies + message on failure", async () => {
    vi.mocked(chatCopilot).mockRejectedValue(new Error("ai down"));
    const res = await chatCopilotAction("s1", "hi");
    expect(res).toEqual({ ok: false, replies: [], message: GENERIC });
  });
});

describe("getOrCreateThreadAction", () => {
  it("returns the thread id on success", async () => {
    vi.mocked(getOrCreateThread).mockResolvedValue(thread);
    const res = await getOrCreateThreadAction("s1", "l1");
    expect(getOrCreateThread).toHaveBeenCalledWith("s1", "l1");
    expect(res).toEqual({ ok: true, threadId: "t1" });
  });

  it("returns an error message on failure", async () => {
    vi.mocked(getOrCreateThread).mockRejectedValue(new Error("nope"));
    const res = await getOrCreateThreadAction("s1", "l1");
    expect(res).toEqual({ ok: false, message: GENERIC });
  });
});

describe("sendMessageAction", () => {
  it("sends directly when the thread exists", async () => {
    vi.mocked(sendMessage).mockResolvedValue({ id: "m1" } as never);
    const res = await sendMessageAction("t1", "hello");
    expect(sendMessage).toHaveBeenCalledWith("t1", "hello");
    expect(res).toEqual({ ok: true, messageId: "m1" });
  });

  it("recovers by creating a thread when the first send fails", async () => {
    vi.mocked(sendMessage)
      .mockRejectedValueOnce(new Error("no thread"))
      .mockResolvedValueOnce({ id: "m1" } as never);
    vi.mocked(getOrCreateThread).mockResolvedValue({ id: "t9" } as never);

    const res = await sendMessageAction("seller-1", "hello", "seller-1");
    expect(getOrCreateThread).toHaveBeenCalledWith("seller-1", "");
    expect(res).toEqual({ ok: true, messageId: "m1", newThreadId: "t9" });
  });

  it("returns an error when recovery also fails", async () => {
    vi.mocked(sendMessage).mockRejectedValue(new Error("send failed"));
    vi.mocked(getOrCreateThread).mockRejectedValue(new Error("create failed"));
    const res = await sendMessageAction("t1", "hello");
    expect(res).toEqual({ ok: false, message: GENERIC });
  });
});

describe("passthrough actions", () => {
  it("markThreadReadAction swallows errors", async () => {
    vi.mocked(markThreadRead).mockRejectedValue(new Error("x"));
    await expect(markThreadReadAction("t1")).resolves.toBeUndefined();
  });

  it("fetchThreadMessagesAction returns the gateway result", async () => {
    const page = { messages: [{ id: "m1" }], olderCursor: "2" };
    vi.mocked(getThreadMessages).mockResolvedValue(page as never);
    const res = await fetchThreadMessagesAction("t1");
    expect(res).toEqual(page);
  });

  it("fetchOlderMessagesAction returns the page of the cursor", async () => {
    const page = { messages: [{ id: "m1" }], olderCursor: "3" };
    vi.mocked(getOlderMessages).mockResolvedValue(page as never);
    const res = await fetchOlderMessagesAction("t1", "2");
    expect(getOlderMessages).toHaveBeenCalledWith("t1", "2");
    expect(res).toEqual({ ok: true, ...page });
  });

  it("fetchOlderMessagesAction reports a failure", async () => {
    vi.mocked(getOlderMessages).mockRejectedValue(new Error("down"));
    const res = await fetchOlderMessagesAction("t1", "2");
    expect(res).toEqual({ ok: false });
  });
});
