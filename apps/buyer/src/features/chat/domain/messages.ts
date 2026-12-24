import type { ThreadMessagesPage, ViewChatMessage } from "@/lib/gateway/chat";
import { MessageType } from "@fe-platform/contract/platform/chat/v1/chat_pb";

export function isListingCardMessage(message: ViewChatMessage): boolean {
  return message.messageType === MessageType.LISTING_CARD;
}

export function mergeNewestPage(
  loaded: ThreadMessagesPage,
  newest: ThreadMessagesPage,
): ThreadMessagesPage {
  if (newest.messages.length === 0) return loaded;
  const ids = new Set(newest.messages.map((m) => m.id));
  const firstShared = loaded.messages.findIndex((m) => ids.has(m.id));
  if (firstShared < 0) return newest;

  const messages = [
    ...loaded.messages.slice(0, firstShared),
    ...newest.messages,
  ];
  const olderCursor =
    firstShared === 0 ? newest.olderCursor : loaded.olderCursor;
  const unchanged =
    olderCursor === loaded.olderCursor &&
    messages.length === loaded.messages.length &&
    messages.every((m, i) => {
      const before = loaded.messages[i];
      return m.id === before?.id && m.content === before.content;
    });
  return unchanged ? loaded : { messages, olderCursor };
}

export function addOlderPage(
  loaded: ThreadMessagesPage,
  older: ThreadMessagesPage,
): ThreadMessagesPage {
  const ids = new Set(loaded.messages.map((m) => m.id));
  return {
    messages: [
      ...older.messages.filter((m) => !ids.has(m.id)),
      ...loaded.messages,
    ],
    olderCursor: older.olderCursor,
  };
}
