import { labelOf } from "@fe-platform/contract/views/labels";

export const ERASED_MESSAGE = labelOf("erasedText", "MESSAGE");

export function quickReplyText(code: string): string {
  return labelOf("quickReply", code);
}
