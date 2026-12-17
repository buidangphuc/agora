import { MessageType } from "@/generated/platform/chat/v1/chat_pb.js";
import type { ViewChatMessage } from "@/lib/gateway/chat";

export function isListingCardMessage(message: ViewChatMessage): boolean {
  return message.messageType === MessageType.LISTING_CARD;
}
