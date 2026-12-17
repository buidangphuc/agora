"use client";

import { useAsyncAction } from "@fe-platform/ui";
import { useEffect, useRef, useState } from "react";

import { MessageType } from "@/generated/platform/chat/v1/chat_pb.js";
import { trackAiInteraction } from "@/lib/analytics/ai";
import type { ViewChatMessage, ViewChatThread } from "@/lib/gateway/chat";
import { ChatView } from "./ChatView";
import {
  chatCopilotAction,
  fetchThreadMessagesAction,
  listQuickRepliesAction,
  markThreadReadAction,
  searchMessagesAction,
  sendMessageAction,
} from "./actions";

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
  currentUserId,
}: {
  threads: ViewChatThread[];
  activeThread?: ViewChatThread;
  initialMessages: ViewChatMessage[];
  currentUserId: string;
}) {
  const [threads, setThreads] = useState<ViewChatThread[]>(initialThreads);
  const [activeThread, setActiveThread] = useState<ViewChatThread | undefined>(
    propActiveThread ||
      (initialThreads.length > 0 ? initialThreads[0] : undefined),
  );
  const [messages, setMessages] = useState<ViewChatMessage[]>(initialMessages);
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

  // Ask team-ai (through the gateway) for reply suggestions based on the last
  // buyer message in the active thread.
  async function loadCopilot() {
    if (!activeThread) return;
    const lastBuyerMsg = [...messages]
      .reverse()
      .find((m) => m.senderId !== currentUserId);
    const result = await copilot.run(() =>
      chatCopilotAction(
        activeThread.sellerId,
        lastBuyerMsg?.content ?? activeThread.lastMessageText ?? "",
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

  // Buyer-facing quick-reply chips configured by the seller (team-chat via the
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
    if (initialMessages.length > 0) {
      setMessages(initialMessages);
    }
  }, [initialMessages]);

  // Smooth scroll to bottom when messages update
  // biome-ignore lint/correctness/useExhaustiveDependencies: scroll when message list updates
  useEffect(() => {
    if (messagesContainerRef.current) {
      messagesContainerRef.current.scrollTop =
        messagesContainerRef.current.scrollHeight;
    }
  }, [messages.length]);

  // Periodic refresh messages for current active thread
  useEffect(() => {
    if (!activeThreadId) return;
    const interval = setInterval(async () => {
      try {
        const msgs = await fetchThreadMessagesAction(activeThreadId);
        if (msgs.length > 0) {
          setMessages((prev) => {
            if (msgs.length !== prev.length) return msgs;
            const lastNew = msgs[msgs.length - 1];
            const lastOld = prev[prev.length - 1];
            if (
              lastNew?.id !== lastOld?.id ||
              lastNew?.content !== lastOld?.content
            ) {
              return msgs;
            }
            return prev;
          });
        }
      } catch {
        // ignore polling error
      }
    }, 4000);
    return () => clearInterval(interval);
  }, [activeThreadId]);

  // Real message search through the gateway (team-chat SearchMessages),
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
    try {
      const msgs = await fetchThreadMessagesAction(t.id);
      setMessages(msgs);
    } catch {
      setMessages([]);
    }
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
        createdAt: new Date().toLocaleTimeString("vi-VN", {
          hour: "2-digit",
          minute: "2-digit",
        }),
        messageType: MessageType.TEXT,
        listingId: "",
        payload: "",
      };
      setMessages((prev) => [...prev, tempMsg]);

      const res = await sendMessageAction(
        activeThread.id,
        content,
        activeThread.sellerId,
      );
      if (res.ok && res.newThreadId && res.newThreadId !== activeThread.id) {
        const updatedThread = { ...activeThread, id: res.newThreadId };
        setActiveThread(updatedThread);
        setThreads((prev) => [
          updatedThread,
          ...prev.filter((item) => item.id !== activeThread.id),
        ]);
      }
    });
  }

  return (
    <ChatView
      threads={threads}
      activeThread={activeThread}
      messages={messages}
      currentUserId={currentUserId}
      isSeller={isSeller}
      text={text}
      sending={send.isRunning}
      searchFilter={searchFilter}
      searchResults={searchResults}
      searching={searchStatus === "searching"}
      copilotReplies={copilotReplies}
      copilotLoading={copilot.isRunning}
      quickReplies={quickReplies}
      messagesContainerRef={messagesContainerRef}
      onSearchFilterChange={setSearchFilter}
      onSelectSearchResult={handleSelectSearchResult}
      onSelectThread={handleSelectThread}
      onCloseThread={() => setActiveThread(undefined)}
      onLoadCopilot={loadCopilot}
      onInsertSuggestion={insertSuggestion}
      onQuickReply={setText}
      onComposerChange={handleComposerChange}
      onSend={handleSend}
    />
  );
}
