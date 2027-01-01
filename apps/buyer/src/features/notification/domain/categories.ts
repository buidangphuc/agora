import { NotificationType } from "@fe-platform/contract/platform/notification/v1/notification_pb";

export type NotificationGroup = "order" | "chat" | "alert" | "system";
export type NotificationTab = "all" | NotificationGroup;

const GROUP_LABEL: Record<NotificationGroup, string> = {
  order: "Đơn hàng",
  chat: "Tin nhắn",
  alert: "Giá & Kho hàng",
  system: "Hệ thống",
};

export const NOTIFICATION_TABS: { id: NotificationTab; label: string }[] = [
  { id: "all", label: "Tất cả" },
  { id: "order", label: GROUP_LABEL.order },
  { id: "chat", label: GROUP_LABEL.chat },
  { id: "alert", label: GROUP_LABEL.alert },
  { id: "system", label: GROUP_LABEL.system },
];

export function groupOf(type: NotificationType): NotificationGroup {
  switch (type) {
    case NotificationType.ORDER:
    case NotificationType.MONEY:
      return "order";
    case NotificationType.CHAT:
      return "chat";
    case NotificationType.PROMOTION:
    case NotificationType.PRICE_DROP:
    case NotificationType.BACK_IN_STOCK:
      return "alert";
    default:
      return "system";
  }
}

export function typeSlug(type: NotificationType): string {
  return NotificationType[type]?.toLowerCase?.() ?? "system";
}

export function groupLabel(group: NotificationGroup): string {
  return GROUP_LABEL[group];
}

/** `?tab=` value to a known tab; anything else is "all". */
export function parseTab(value: string | undefined): NotificationTab {
  return NOTIFICATION_TABS.some((t) => t.id === value)
    ? (value as NotificationTab)
    : "all";
}
