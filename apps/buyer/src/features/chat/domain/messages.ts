import type { ViewChatMessage } from "@/lib/gateway/chat";
import { MessageType } from "@fe-platform/contract/platform/chat/v1/chat_pb";

export function isListingCardMessage(message: ViewChatMessage): boolean {
  return message.messageType === MessageType.LISTING_CARD;
}
