import "server-only";

import { formatDateTime, formatTime } from "@/domain/dateTime";
import {
  type ChatMessage,
  type ChatThread,
  type GetThreadMessagesResponse,
  MessageType,
  QuickReply,
} from "@fe-platform/contract/platform/chat/v1/chat_pb";
import { labelOf } from "@fe-platform/contract/views/labels";
import { getImageUrl } from "../media.js";
import { makeClients } from "./client.js";
import { getToken } from "./session.js";

export { MessageType };

function gateway() {
  return makeClients(getToken());
}

export interface ViewChatThread {
  id: string;
  buyerId: string;
  sellerId: string;
  listingId: string;
  listingTitle: string;
  listingImageUrl: string;
  lastMessageText: string;
  lastMessageErased?: boolean;
  lastMessageAt: string;
  unreadCountBuyer: number;
  unreadCountSeller: number;
  createdAt: string;
  updatedAt: string;
}

export interface ViewChatMessage {
  id: string;
  threadId: string;
  senderId: string;
  senderName: string;
  content: string;
  createdAt: string;
  messageType: MessageType;
  listingId: string;
  payload: string;
  erased?: boolean;
  unsynced?: boolean;
}

export interface ThreadMessagesPage {
  messages: ViewChatMessage[];
  olderCursor: string;
}

function mapThread(t: ChatThread): ViewChatThread {
  let lastMessageAt = "";
  if (t.lastMessageAt) {
    lastMessageAt = formatTime(Number(t.lastMessageAt.seconds) * 1000);
  }
  let createdAt = "";
  if (t.createdAt) {
    createdAt = formatDateTime(Number(t.createdAt.seconds) * 1000);
  }
  let updatedAt = "";
  if (t.updatedAt) {
    updatedAt = formatDateTime(Number(t.updatedAt.seconds) * 1000);
  }

  return {
    id: t.id,
    buyerId: t.buyerId,
    sellerId: t.sellerId,
    listingId: t.listingId,
    listingTitle: t.listingTitle,
    listingImageUrl: getImageUrl(t.listingImageUrl),
    lastMessageText: t.lastMessageText,
    lastMessageErased: t.lastMessageErased,
    lastMessageAt,
    unreadCountBuyer: t.unreadCountBuyer,
    unreadCountSeller: t.unreadCountSeller,
    createdAt,
    updatedAt,
  };
}

function mapMessage(m: ChatMessage): ViewChatMessage {
  let createdAt = "";
  if (m.createdAt) {
    createdAt = formatTime(Number(m.createdAt.seconds) * 1000);
  }
  return {
    id: m.id,
    threadId: m.threadId,
    senderId: m.senderId,
    senderName: m.erased
      ? labelOf("erasedText", "PERSON")
      : m.senderName || "Người dùng",
    content: m.content,
    createdAt,
    messageType: m.messageType,
    listingId: m.listingId,
    payload: m.payload,
    erased: m.erased,
  };
}

function mapPage(res: GetThreadMessagesResponse): ThreadMessagesPage {
  return {
    messages: res.messages.map(mapMessage),
    olderCursor: res.page?.nextCursor ?? "",
  };
}

export async function getOrCreateThread(
  sellerId: string,
  listingId: string,
): Promise<ViewChatThread> {
  const res = await gateway().chat.getOrCreateThread({
    sellerId,
    listingId,
  });
  if (!res.thread) throw new Error("get or create thread failed");
  return mapThread(res.thread);
}

export async function listThreads(): Promise<ViewChatThread[]> {
  try {
    const res = await gateway().chat.listThreads({});
    return res.threads.map(mapThread);
  } catch {
    return [];
  }
}

export async function getThreadMessages(
  threadId: string,
): Promise<ThreadMessagesPage> {
  try {
    return mapPage(await gateway().chat.getThreadMessages({ threadId }));
  } catch {
    return { messages: [], olderCursor: "" };
  }
}

export async function getOlderMessages(
  threadId: string,
  cursor: string,
): Promise<ThreadMessagesPage> {
  return mapPage(
    await gateway().chat.getThreadMessages({ threadId, page: { cursor } }),
  );
}

export async function searchMessages(
  query: string,
): Promise<ViewChatMessage[]> {
  if (!query.trim()) return [];
  try {
    const res = await gateway().chat.searchMessages({
      query,
      page: { cursor: "", pageSize: 24 },
    });
    return res.messages.map(mapMessage);
  } catch {
    return [];
  }
}

export async function sendMessage(
  threadId: string,
  content: string,
): Promise<ViewChatMessage> {
  const res = await gateway().chat.sendMessage({
    threadId,
    content,
  });
  if (!res.message) throw new Error("send message failed");
  return mapMessage(res.message);
}

export async function markThreadRead(threadId: string): Promise<void> {
  try {
    await gateway().chat.markThreadRead({ threadId });
  } catch {
    // Ignore error on mark read
  }
}

/** Built-in quick-reply chips shown to buyers in a thread. */
export async function listQuickReplies(sellerId: string): Promise<string[]> {
  try {
    const res = await gateway().chat.listQuickReplies({ sellerId });
    return res.replies.flatMap((reply) =>
      reply !== QuickReply.UNSPECIFIED && QuickReply[reply]
        ? [QuickReply[reply]]
        : [],
    );
  } catch {
    return [];
  }
}
