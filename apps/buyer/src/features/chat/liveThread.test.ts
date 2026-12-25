import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type { ThreadMessagesPage } from "@/lib/gateway/chat";
import { fetchThreadMessagesAction } from "./actions";
import { startLiveThread } from "./liveThread";

vi.mock("./actions", () => ({ fetchThreadMessagesAction: vi.fn() }));

class FakeEventSource {
  static all: FakeEventSource[] = [];
  onopen: (() => void) | null = null;
  onmessage: (() => void) | null = null;
  onerror: (() => void) | null = null;
  closed = false;
  private named: Record<string, () => void> = {};

  constructor(
    readonly url: string,
    readonly init?: EventSourceInit,
  ) {
    FakeEventSource.all.push(this);
  }
  addEventListener(name: string, listener: () => void) {
    this.named[name] = listener;
  }
  emit(name: string) {
    this.named[name]?.();
  }
  close() {
    this.closed = true;
  }
}

const page = { messages: [], olderCursor: "" };
const reads = () => vi.mocked(fetchThreadMessagesAction).mock.calls.length;
const streams = () => FakeEventSource.all.length;
const pass = (ms: number) => vi.advanceTimersByTimeAsync(ms);

function latest(): FakeEventSource {
  const source = FakeEventSource.all.at(-1);
  if (!source) throw new Error("no stream was opened");
  return source;
}

function setTab(state: "hidden" | "visible") {
  vi.spyOn(document, "visibilityState", "get").mockReturnValue(state);
  document.dispatchEvent(new Event("visibilitychange"));
}

let stop: () => void;
let onPage: ReturnType<typeof vi.fn<(page: ThreadMessagesPage) => void>>;

function start(threadId = "t1") {
  onPage = vi.fn();
  stop = startLiveThread(threadId, onPage);
}

async function startOpen() {
  start();
  latest().onopen?.();
  await pass(0);
}

beforeEach(() => {
  vi.useFakeTimers();
  vi.clearAllMocks();
  vi.stubEnv("NEXT_PUBLIC_GATEWAY_URL", "https://api.example.test");
  FakeEventSource.all = [];
  vi.stubGlobal("EventSource", FakeEventSource);
  vi.mocked(fetchThreadMessagesAction).mockResolvedValue(page);
});

afterEach(() => {
  stop();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  vi.unstubAllEnvs();
  vi.useRealTimers();
});

describe("startLiveThread", () => {
  it("reads the newest page when the stream opens and once per hint", async () => {
    start("t/1");
    expect(latest().url).toBe(
      "https://api.example.test/api/events/live?room=chat%3At%2F1",
    );
    expect(latest().init).toEqual({ withCredentials: true });
    expect(reads()).toBe(0);

    latest().onopen?.();
    await pass(0);
    expect(reads()).toBe(1);

    latest().onmessage?.();
    await pass(0);
    expect(reads()).toBe(2);
    expect(fetchThreadMessagesAction).toHaveBeenLastCalledWith("t/1");
    expect(onPage).toHaveBeenCalledTimes(2);
    expect(onPage).toHaveBeenLastCalledWith(page);
  });

  it("joins the hints that arrive during a read into one more read", async () => {
    await startOpen();
    let answer: (value: typeof page) => void = () => {};
    vi.mocked(fetchThreadMessagesAction).mockReturnValueOnce(
      new Promise((resolve) => {
        answer = resolve;
      }),
    );
    latest().onmessage?.();
    for (let i = 0; i < 10; i++) latest().onmessage?.();
    await pass(0);
    expect(reads()).toBe(2);

    answer(page);
    await pass(0);
    expect(reads()).toBe(3);
  });

  it("goes on after a read that fails", async () => {
    await startOpen();
    vi.mocked(fetchThreadMessagesAction).mockRejectedValueOnce(new Error("x"));
    latest().onmessage?.();
    await pass(0);
    latest().onmessage?.();
    await pass(0);
    expect(reads()).toBe(3);
    expect(onPage).toHaveBeenCalledTimes(2);
  });

  it("polls every 4 seconds without a stream and every 30 seconds with one", async () => {
    start();
    await pass(8_000);
    expect(reads()).toBe(2);

    latest().onopen?.();
    await pass(0);
    expect(reads()).toBe(3);
    await pass(29_999);
    expect(reads()).toBe(3);
    await pass(1);
    expect(reads()).toBe(4);

    latest().onerror?.();
    await pass(0);
    expect(reads()).toBe(5);
    await pass(4_000);
    expect(reads()).toBe(6);
  });

  it("polls every 4 seconds in a browser without EventSource", async () => {
    vi.stubGlobal("EventSource", undefined);
    start();
    await pass(8_000);
    expect(reads()).toBe(2);
  });

  it("reads the newest page before it opens a closed stream again", async () => {
    await startOpen();
    let answer: (value: typeof page) => void = () => {};
    vi.mocked(fetchThreadMessagesAction).mockReturnValueOnce(
      new Promise((resolve) => {
        answer = resolve;
      }),
    );
    latest().onerror?.();
    expect(latest().closed).toBe(true);
    await pass(3_000);
    expect(reads()).toBe(2);
    expect(streams()).toBe(1);

    answer(page);
    await pass(1_000);
    expect(streams()).toBe(2);
  });

  it("opens the stream again after the unauthenticated event", async () => {
    await startOpen();
    const first = latest();
    first.emit("unauthenticated");
    first.onerror?.();
    expect(first.closed).toBe(true);
    await pass(0);
    expect(reads()).toBe(2);
    await pass(1_000);
    expect(streams()).toBe(2);
  });

  it("waits longer after each failure and stops after five", async () => {
    start();
    for (const wait of [1_000, 2_000, 4_000, 8_000]) {
      const before = streams();
      latest().onerror?.();
      await pass(wait - 1);
      expect(streams()).toBe(before);
      await pass(1);
      expect(streams()).toBe(before + 1);
    }
    latest().onerror?.();
    await pass(0);
    const before = reads();
    await pass(60_000);
    expect(streams()).toBe(5);
    expect(reads()).toBe(before + 15);

    setTab("hidden");
    setTab("visible");
    expect(streams()).toBe(6);
  });

  it("counts failures from the last stream that opened", async () => {
    await startOpen();
    for (let i = 0; i < 6; i++) {
      latest().onerror?.();
      await pass(1_000);
      latest().onopen?.();
      await pass(0);
    }
    expect(streams()).toBe(7);
  });

  it("closes the stream of a hidden tab and opens it when shown", async () => {
    await startOpen();
    setTab("hidden");
    expect(latest().closed).toBe(true);
    await pass(60_000);
    expect(streams()).toBe(1);
    expect(reads()).toBe(1);

    setTab("visible");
    expect(streams()).toBe(2);
    latest().onopen?.();
    await pass(0);
    expect(reads()).toBe(2);
  });

  it("opens no stream in a tab that was hidden during the wait", async () => {
    await startOpen();
    latest().onerror?.();
    await pass(500);
    setTab("hidden");
    await pass(60_000);
    expect(streams()).toBe(1);
  });

  it("holds nothing after the stop and drops a late page", async () => {
    await startOpen();
    let answer: (value: typeof page) => void = () => {};
    vi.mocked(fetchThreadMessagesAction).mockReturnValueOnce(
      new Promise((resolve) => {
        answer = resolve;
      }),
    );
    latest().onmessage?.();
    stop();
    expect(latest().closed).toBe(true);
    answer(page);
    await pass(60_000);
    setTab("visible");
    expect(onPage).toHaveBeenCalledTimes(1);
    expect(reads()).toBe(2);
    expect(streams()).toBe(1);
  });
});
