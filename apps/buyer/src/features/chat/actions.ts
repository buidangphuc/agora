"use server";

import { errorText } from "@fe-platform/contract/views/refusals";
import { revalidatePath } from "next/cache";

import { chatCopilot } from "@/lib/gateway/ai";
import {
  type ThreadMessagesPage,
  getOlderMessages,
  getOrCreateThread,
  getThreadMessages,
  listQuickReplies,
  markThreadRead,
  searchMessages,
  sendMessage,
} from "@/lib/gateway/chat";

/** Server Action: AI copilot reply suggestions for a seller (through the gateway). */
export async function chatCopilotAction(
  sellerId: string,
  buyerMessage: string,
  listingId = "",
): Promise<{
  ok: boolean;
  replies: string[];
  requestId?: string;
  modelVersion?: string;
  message?: string;
}> {
  try {
    const res = await chatCopilot(sellerId, buyerMessage, listingId);
    return {
      ok: true,
      replies: res.quickReplies,
      requestId: res.requestId,
      modelVersion: res.modelVersion,
    };
  } catch (err) {
    return {
      ok: false,
      replies: [],
      message: errorText(err, "buyer"),
    };
  }
}

export async function getOrCreateThreadAction(
  sellerId: string,
  listingId: string,
): Promise<{ ok: boolean; threadId?: string; message?: string }> {
  try {
    const thread = await getOrCreateThread(sellerId, listingId);
    revalidatePath("/chat");
    return { ok: true, threadId: thread.id };
  } catch (err) {
    return {
      ok: false,
      message: errorText(err, "buyer"),
    };
  }
}

export async function sendMessageAction(
  threadId: string,
  content: string,
  sellerId?: string,
): Promise<{
  ok: boolean;
  messageId?: string;
  newThreadId?: string;
  message?: string;
}> {
  try {
    const sent = await sendMessage(threadId, content);
    revalidatePath(`/chat/${threadId}`);
    revalidatePath("/chat");
    return { ok: true, messageId: sent.id };
  } catch (err) {
    // If thread does not exist yet in DB (direct URL navigation), initialize thread then send
    try {
      const targetSeller = sellerId || threadId;
      const thread = await getOrCreateThread(targetSeller, "");
      const sent = await sendMessage(thread.id, content);
      revalidatePath(`/chat/${thread.id}`);
      revalidatePath("/chat");
      return { ok: true, messageId: sent.id, newThreadId: thread.id };
    } catch {
      return {
        ok: false,
        message: errorText(err, "buyer"),
      };
    }
  }
}

export async function markThreadReadAction(threadId: string): Promise<void> {
  try {
    await markThreadRead(threadId);
  } catch {
    // Silent read receipt
  }
}

export async function fetchThreadMessagesAction(threadId: string) {
  return await getThreadMessages(threadId);
}

export async function fetchOlderMessagesAction(
  threadId: string,
  cursor: string,
): Promise<({ ok: true } & ThreadMessagesPage) | { ok: false }> {
  try {
    return { ok: true, ...(await getOlderMessages(threadId, cursor)) };
  } catch {
    return { ok: false };
  }
}

/** Server Action: full-text message search through the gateway (chat). */
export async function searchMessagesAction(query: string) {
  return await searchMessages(query);
}

/** Server Action: built-in quick-reply chips for a thread. */
export async function listQuickRepliesAction(
  sellerId: string,
): Promise<string[]> {
  return await listQuickReplies(sellerId);
}
