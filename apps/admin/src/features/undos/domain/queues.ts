import {
  UndoKind,
  UndoQueue,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import { labelOf } from "@fe-platform/contract/views/labels";

import type { UndoQueueCountRow } from "@/lib/gateway/undos";

export const UNDOS_PATH = "/admin/undos";

export const disputeHref = (disputeId: string) =>
  `/admin/disputes?dispute=${encodeURIComponent(disputeId)}`;

export function queueOf(name: string | undefined): UndoQueue {
  const key = name?.toUpperCase() as keyof typeof UndoQueue;
  return Object.hasOwn(UndoQueue, key)
    ? (UndoQueue[key] as UndoQueue)
    : UndoQueue.UNSPECIFIED;
}

export function queueHref(queue: UndoQueue, cursor = "") {
  const q = new URLSearchParams({ queue: UndoQueue[queue].toLowerCase() });
  if (cursor) q.set("cursor", cursor);
  return `${UNDOS_PATH}?${q}`;
}

const HOUR = 60 * 60 * 1000;

export function ageText(since: string, now: number): string {
  const ms = Math.max(0, now - Date.parse(since));
  if (ms >= 24 * HOUR) return `${Math.floor(ms / (24 * HOUR))} ngày`;
  if (ms >= HOUR) return `${Math.floor(ms / HOUR)} giờ`;
  return `${Math.floor(ms / 60_000)} phút`;
}

export const countText = (count: number) =>
  count >= 1000 ? "1000+" : String(count);

export const kindText = (kind: UndoKind) => labelOf("undoKind", UndoKind[kind]);

export const tabId = (queue: UndoQueue) => UndoQueue[queue];

export function queueTab(
  { queue, count, oldestSince }: UndoQueueCountRow,
  now: number,
) {
  const oldest =
    count > 0 && oldestSince ? `, lâu nhất ${ageText(oldestSince, now)}` : "";
  return {
    id: UndoQueue[queue],
    label: `${labelOf("undoQueue", UndoQueue[queue])} (${countText(count)}${oldest})`,
  };
}

export const isTransferQueue = (queue: UndoQueue) =>
  queue === UndoQueue.STUCK || queue === UndoQueue.ON_THE_WAY;

export const isDisputeQueue = (queue: UndoQueue) =>
  queue === UndoQueue.IN_DISPUTE;
