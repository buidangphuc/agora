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
  const unsynced = loaded.messages.filter((m) => m.unsynced && !ids.has(m.id));
  const synced = loaded.messages.filter((m) => !unsynced.includes(m));
  const firstShared = synced.findIndex((m) => ids.has(m.id));
  if (firstShared < 0) {
    return { ...newest, messages: [...newest.messages, ...unsynced] };
  }

  const messages = [
    ...synced.slice(0, firstShared),
    ...newest.messages,
    ...unsynced,
  ];
  const olderCursor =
    firstShared === 0 ? newest.olderCursor : loaded.olderCursor;
  const unchanged =
    olderCursor === loaded.olderCursor &&
    messages.length === loaded.messages.length &&
    messages.every((m, i) => {
      const before = loaded.messages[i];
      return (
        m.id === before?.id &&
        m.content === before.content &&
        m.unsynced === before.unsynced
      );
    });
  return unchanged ? loaded : { messages, olderCursor };
}

export function settleSentMessage(
  loaded: ThreadMessagesPage,
  temporaryId: string,
  serverId: string | undefined,
): ThreadMessagesPage {
  const drop = !serverId || loaded.messages.some((m) => m.id === serverId);
  return {
    ...loaded,
    messages: drop
      ? loaded.messages.filter((m) => m.id !== temporaryId)
      : loaded.messages.map((m) =>
          m.id === temporaryId ? { ...m, id: serverId } : m,
        ),
  };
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
