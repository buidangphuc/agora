"use client";

import { useAsyncAction } from "@fe-platform/ui";
import { useEffect, useLayoutEffect, useRef, useState } from "react";

import { formatTime } from "@/domain/dateTime";
import { trackAiInteraction } from "@/lib/analytics/ai";
import type {
  ThreadMessagesPage,
  ViewChatMessage,
  ViewChatThread,
} from "@/lib/gateway/chat";
import type { ShopRef } from "@/lib/gateway/shops";
import { MessageType } from "@fe-platform/contract/platform/chat/v1/chat_pb";
import { ChatView } from "./ChatView";
import {
  chatCopilotAction,
  fetchOlderMessagesAction,
  fetchThreadMessagesAction,
  listQuickRepliesAction,
  markThreadReadAction,
  searchMessagesAction,
  sendMessageAction,
} from "./actions";
import {
  addOlderPage,
  mergeNewestPage,
  settleSentMessage,
} from "./domain/messages";
import { startLiveThread } from "./liveThread";

// Default fallback suggestions before the seller asks the AI copilot.
const DEFAULT_COPILOT_REPLIES = [
  "Dạ shop còn sẵn hàng giao ngay trong 2h ạ! 🚀",
  "Đơn hàng của bạn đang được đóng gói và giao sớm nhé! 📦",
  "Sản phẩm được bảo hành chính hãng 12 tháng ạ! ⭐",
];

export function Chat({
  threads: initialThreads,
  activeThread: propActiveThread,
  initialMessages,
  initialOlderCursor = "",
  currentUserId,
  shops,
}: {
  threads: ViewChatThread[];
  activeThread?: ViewChatThread;
  initialMessages: ViewChatMessage[];
  initialOlderCursor?: string;
  currentUserId: string;
  shops?: Record<string, ShopRef>;
}) {
  const [threads, setThreads] = useState<ViewChatThread[]>(initialThreads);
  const [activeThread, setActiveThread] = useState<ViewChatThread | undefined>(
    propActiveThread ||
      (initialThreads.length > 0 ? initialThreads[0] : undefined),
  );
  const [loaded, setLoaded] = useState<ThreadMessagesPage>({
    messages: initialMessages,
    olderCursor: initialOlderCursor,
  });
  const { messages, olderCursor } = loaded;
  const loadedRef = useRef(loaded);
  loadedRef.current = loaded;
  const older = useAsyncAction();
  const [olderFailed, setOlderFailed] = useState(false);
  const [text, setText] = useState("");
  const send = useAsyncAction();
  const [searchFilter, setSearchFilter] = useState("");
  const [searchResults, setSearchResults] = useState<ViewChatMessage[]>([]);
  const [searchStatus, setSearchStatus] = useState<"idle" | "searching">(
    "idle",
  );
  const [copilotReplies, setCopilotReplies] = useState<string[]>(
    DEFAULT_COPILOT_REPLIES,
  );
  const copilot = useAsyncAction();
  const [quickReplies, setQuickReplies] = useState<string[]>([]);
  const messagesContainerRef = useRef<HTMLDivElement>(null);
  const distanceFromEnd = useRef<number | null>(null);

  // The inserted copilot suggestion still waiting for its first edit.
  const [copilotProv, setCopilotProv] = useState<
    { requestId: string; modelVersion: string } | undefined
  >(undefined);
  const insertedSuggestion = useRef<string | null>(null);

  function insertSuggestion(sug: string) {
    setText(sug);
    insertedSuggestion.current = sug;
    trackAiInteraction(
      "chat_copilot",
      "accepted",
      activeThread?.listingId,
      copilotProv,
    );
  }

  function handleComposerChange(value: string) {
    setText(value);
    if (
      insertedSuggestion.current !== null &&
      value !== insertedSuggestion.current
    ) {
      insertedSuggestion.current = null;
      trackAiInteraction(
        "chat_copilot",
        "edited",
        activeThread?.listingId,
        copilotProv,
      );
    }
  }

  const isSeller = !!activeThread && activeThread.sellerId === currentUserId;

  const otherMessages = messages.filter((m) => m.senderId !== currentUserId);
  const copilotSource =
    [...otherMessages].reverse().find((m) => !m.erased)?.content ??
    (otherMessages.length > 0 ? "" : (activeThread?.lastMessageText ?? ""));
  const copilotDisabled =
    !copilotSource &&
    (activeThread?.lastMessageErased || otherMessages.some((m) => m.erased));

  // Ask ai (through the gateway) for reply suggestions based on the last
  // buyer message in the active thread.
  async function loadCopilot() {
    if (!activeThread) return;
    const result = await copilot.run(() =>
      chatCopilotAction(
        activeThread.sellerId,
        copilotSource,
        activeThread.listingId,
      ),
    );
    if (!result.ok) return;
    const res = result.value;
    if (res.ok && res.replies.length > 0) {
      setCopilotReplies(res.replies);
      const prov = {
        requestId: res.requestId ?? "",
        modelVersion: res.modelVersion ?? "",
      };
      setCopilotProv(prov);
      trackAiInteraction("chat_copilot", "shown", activeThread.listingId, prov);
    }
  }

  const activeThreadId = activeThread?.id;
  const shownThreadId = useRef(activeThreadId);
  shownThreadId.current = activeThreadId;
  const initialThreadId = propActiveThread?.id ?? initialThreads[0]?.id;

  // A thread switch disarms the pending copilot "edited" event.
  // biome-ignore lint/correctness/useExhaustiveDependencies: reset only when the thread changes
  useEffect(() => {
    insertedSuggestion.current = null;
  }, [activeThreadId]);

  // Mark read once when active thread ID changes
  useEffect(() => {
    if (activeThreadId) {
      markThreadReadAction(activeThreadId);
    }
  }, [activeThreadId]);

  // Buyer-facing quick-reply chips (built into the chat service, via the
  // gateway). Loaded per active thread; empty when none / seller side.
  const activeSellerId = activeThread?.sellerId;
  useEffect(() => {
    if (!activeSellerId || isSeller) {
      setQuickReplies([]);
      return;
    }
    let cancelled = false;
    listQuickRepliesAction(activeSellerId).then((chips) => {
      if (!cancelled) setQuickReplies(chips);
    });
    return () => {
      cancelled = true;
    };
  }, [activeSellerId, isSeller]);

  // Sync initial messages when props change
  useEffect(() => {
    if (initialThreadId !== shownThreadId.current) return;
    setLoaded((prev) =>
      mergeNewestPage(prev, {
        messages: initialMessages,
        olderCursor: initialOlderCursor,
      }),
    );
  }, [initialThreadId, initialMessages, initialOlderCursor]);

  useLayoutEffect(() => {
    const container = messagesContainerRef.current;
    if (container && distanceFromEnd.current !== null) {
      container.scrollTop = container.scrollHeight - distanceFromEnd.current;
    }
    distanceFromEnd.current = null;
  });

  const lastMessageId = messages[messages.length - 1]?.id;

  // Smooth scroll to bottom when a new last message appears
  // biome-ignore lint/correctness/useExhaustiveDependencies: scroll when the last message changes
  useEffect(() => {
    if (messagesContainerRef.current) {
      messagesContainerRef.current.scrollTop =
        messagesContainerRef.current.scrollHeight;
    }
  }, [lastMessageId]);

  useEffect(() => {
    if (!activeThreadId) return;
    return startLiveThread(activeThreadId, (newest) =>
      setLoaded((prev) => mergeNewestPage(prev, newest)),
    );
  }, [activeThreadId]);

  // Real message search through the gateway (the chat service SearchMessages),
  // debounced. Empty query clears results and restores the thread list.
  useEffect(() => {
    const q = searchFilter.trim();
    if (!q) {
      setSearchResults([]);
      setSearchStatus("idle");
      return;
    }
    setSearchStatus("searching");
    const handle = setTimeout(async () => {
      try {
        const msgs = await searchMessagesAction(q);
        setSearchResults(msgs);
      } catch {
        setSearchResults([]);
      } finally {
        setSearchStatus("idle");
      }
    }, 300);
    return () => clearTimeout(handle);
  }, [searchFilter]);

  // Jump to the thread a matched message belongs to (when it's in the list).
  function handleSelectSearchResult(m: ViewChatMessage) {
    const thread = threads.find((t) => t.id === m.threadId);
    if (thread) {
      handleSelectThread(thread);
    }
    setSearchFilter("");
  }

  async function handleSelectThread(t: ViewChatThread) {
    setActiveThread(t);
    // Keep URL clean as /chat
    if (typeof window !== "undefined") {
      window.history.replaceState(null, "", "/chat");
    }
    setOlderFailed(false);
    shownThreadId.current = t.id;
    setLoaded((prev) => ({
      messages: prev.messages.filter((m) => !m.unsynced),
      olderCursor: "",
    }));
    const page = await fetchThreadMessagesAction(t.id).catch(() => ({
      messages: [],
      olderCursor: "",
    }));
    if (shownThreadId.current === t.id) setLoaded(page);
  }

  async function handleLoadOlder() {
    if (!activeThreadId || !olderCursor) return;
    const firstId = messages[0]?.id;
    const loadedIds = new Set(messages.map((m) => m.id));
    setOlderFailed(false);
    const result = await older.run(async () => {
      let page = await fetchOlderMessagesAction(activeThreadId, olderCursor);
      while (
        page.ok &&
        page.olderCursor &&
        page.messages.every((m) => loadedIds.has(m.id))
      ) {
        page = await fetchOlderMessagesAction(activeThreadId, page.olderCursor);
      }
      return page;
    });
    const now = loadedRef.current;
    if (now.messages[0]?.id !== firstId || now.olderCursor !== olderCursor) {
      return;
    }
    if (!result.ok || !result.value.ok) {
      setOlderFailed(true);
      return;
    }
    const page = result.value;
    const container = messagesContainerRef.current;
    if (container) {
      distanceFromEnd.current = container.scrollHeight - container.scrollTop;
    }
    setLoaded((prev) => addOlderPage(prev, page));
  }

  async function handleSend(e: React.FormEvent) {
    e.preventDefault();
    if (!activeThread || !text.trim()) return;
    const content = text.trim();
    await send.run(async () => {
      insertedSuggestion.current = null;
      setText("");

      const tempMsg: ViewChatMessage = {
        id: `temp-${Date.now()}`,
        threadId: activeThread.id,
        senderId: currentUserId,
        senderName: "Tôi",
        content,
        createdAt: formatTime(new Date()),
        messageType: MessageType.TEXT,
        listingId: "",
        payload: "",
        unsynced: true,
      };
      setLoaded((prev) => ({
        ...prev,
        messages: [...prev.messages, tempMsg],
      }));

      let sentId: string | undefined;
      try {
        const res = await sendMessageAction(
          activeThread.id,
          content,
          activeThread.sellerId,
        );
        sentId = res.messageId;
        if (res.ok && res.newThreadId && res.newThreadId !== activeThread.id) {
          const updatedThread = { ...activeThread, id: res.newThreadId };
          setActiveThread(updatedThread);
          setThreads((prev) => [
            updatedThread,
            ...prev.filter((item) => item.id !== activeThread.id),
          ]);
        }
      } finally {
        setLoaded((prev) => settleSentMessage(prev, tempMsg.id, sentId));
      }
    });
  }

  return (
    <ChatView
      threads={threads}
      activeThread={activeThread}
      messages={messages}
      shops={shops}
      hasOlder={olderCursor !== ""}
      loadingOlder={older.isRunning}
      olderFailed={olderFailed}
      currentUserId={currentUserId}
      isSeller={isSeller}
      text={text}
      sending={send.isRunning}
      searchFilter={searchFilter}
      searchResults={searchResults}
      searching={searchStatus === "searching"}
      copilotReplies={copilotReplies}
      copilotLoading={copilot.isRunning}
      copilotDisabled={copilotDisabled}
      quickReplies={quickReplies}
      messagesContainerRef={messagesContainerRef}
      onSearchFilterChange={setSearchFilter}
      onSelectSearchResult={handleSelectSearchResult}
      onSelectThread={handleSelectThread}
      onLoadOlder={handleLoadOlder}
      onCloseThread={() => setActiveThread(undefined)}
      onLoadCopilot={loadCopilot}
      onInsertSuggestion={insertSuggestion}
      onQuickReply={setText}
      onComposerChange={handleComposerChange}
      onSend={handleSend}
    />
  );
}
