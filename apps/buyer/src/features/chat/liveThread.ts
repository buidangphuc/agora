import type { ThreadMessagesPage } from "@/lib/gateway/chat";
import { unstable_rethrow } from "next/navigation";
import { fetchThreadMessagesAction } from "./actions";

const POLL_WITH_STREAM_MS = 30_000;
const POLL_WITHOUT_STREAM_MS = 4_000;
const FIRST_RETRY_MS = 1_000;
const MAX_FAILURES = 5;

function roomUrl(threadId: string): string {
  const gateway =
    process.env.NEXT_PUBLIC_GATEWAY_URL?.trim() || "http://localhost:8080";
  return `${gateway}/api/events/live?room=${encodeURIComponent(`chat:${threadId}`)}`;
}

export function startLiveThread(
  threadId: string,
  onPage: (page: ThreadMessagesPage) => void,
): () => void {
  let source: EventSource | null = null;
  let failures = 0;
  let stopped = false;
  let reading: Promise<void> | null = null;
  let readAgain = false;
  let poll: ReturnType<typeof setInterval> | undefined;
  let retry: ReturnType<typeof setTimeout> | undefined;

  const active = () => !stopped && document.visibilityState !== "hidden";

  async function readUntilCurrent() {
    try {
      do {
        readAgain = false;
        const page = await fetchThreadMessagesAction(threadId).catch(
          (thrown) => {
            unstable_rethrow(thrown);
            return null;
          },
        );
        if (page && !stopped) onPage(page);
      } while (readAgain && !stopped);
    } finally {
      reading = null;
    }
  }

  function read(): Promise<void> {
    if (reading) readAgain = true;
    else reading = readUntilCurrent();
    return reading;
  }

  function pollEvery(ms: number) {
    clearInterval(poll);
    poll = setInterval(read, ms);
  }

  function closeStream() {
    source?.close();
    source = null;
  }

  async function reopenAfterRead() {
    closeStream();
    failures += 1;
    pollEvery(POLL_WITHOUT_STREAM_MS);
    await read();
    if (!active() || failures >= MAX_FAILURES) return;
    clearTimeout(retry);
    retry = setTimeout(openStream, FIRST_RETRY_MS * 2 ** (failures - 1));
  }

  function openStream() {
    if (!active() || source || typeof EventSource === "undefined") return;
    const stream = new EventSource(roomUrl(threadId), {
      withCredentials: true,
    });
    source = stream;
    const lost = () => {
      if (source === stream) void reopenAfterRead();
    };
    stream.onopen = () => {
      failures = 0;
      pollEvery(POLL_WITH_STREAM_MS);
      void read();
    };
    stream.onmessage = () => void read();
    stream.onerror = lost;
    stream.addEventListener("unauthenticated", lost);
  }

  function pause() {
    clearInterval(poll);
    clearTimeout(retry);
    closeStream();
  }

  function resume() {
    failures = 0;
    pollEvery(POLL_WITHOUT_STREAM_MS);
    openStream();
  }

  function followTab() {
    if (document.visibilityState === "hidden") pause();
    else if (!source) resume();
  }

  document.addEventListener("visibilitychange", followTab);
  if (active()) resume();

  return () => {
    stopped = true;
    document.removeEventListener("visibilitychange", followTab);
    pause();
  };
}
