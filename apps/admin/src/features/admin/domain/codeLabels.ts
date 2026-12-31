import { UserStatusReason } from "@fe-platform/contract/platform/identity/v1/identity_pb";

export type ServiceHealthStatus =
  | "HEALTHY"
  | "DEGRADED"
  | "IDLE"
  | "NO_DATA"
  | "UNKNOWN";

export type TrackingStatus = "OK" | "DEGRADED";

export type TrackingReason =
  | "stale"
  | "lagging"
  | "incomplete"
  | "ga4_missing"
  | "ga4_divergence";

const UNKNOWN_TEXT = "Không xác định";

export const STATUS_REASON_TEXT: Record<UserStatusReason, string> = {
  [UserStatusReason.UNSPECIFIED]: "",
  [UserStatusReason.POLICY_VIOLATION]: "Vi phạm chính sách",
  [UserStatusReason.FRAUD]: "Gian lận",
  [UserStatusReason.COUNTERFEIT]: "Hàng giả",
  [UserStatusReason.ABUSE]: "Lạm dụng",
  [UserStatusReason.SCAM]: "Lừa đảo",
  [UserStatusReason.SPAM]: "Spam",
  [UserStatusReason.OTHER]: "Khác",
  [UserStatusReason.EMPLOYMENT_ENDED]: "Đã nghỉ việc",
  [UserStatusReason.EMPLOYMENT_RESTORED]: "Làm việc trở lại",
};

export const CALLER_STATUS_REASONS: UserStatusReason[] = [
  UserStatusReason.POLICY_VIOLATION,
  UserStatusReason.FRAUD,
  UserStatusReason.COUNTERFEIT,
  UserStatusReason.ABUSE,
  UserStatusReason.SCAM,
  UserStatusReason.SPAM,
  UserStatusReason.OTHER,
];

const SERVICE_HEALTH_TEXT: Record<ServiceHealthStatus, string> = {
  HEALTHY: "Hoạt động tốt",
  DEGRADED: "Suy giảm",
  IDLE: "Không có lưu lượng",
  NO_DATA: "Không có số liệu",
  UNKNOWN: UNKNOWN_TEXT,
};

const TRACKING_STATUS_TEXT: Record<TrackingStatus, string> = {
  OK: "Ổn định",
  DEGRADED: "Suy giảm",
};

const TRACKING_REASON_TEXT: Record<TrackingReason, string> = {
  stale: "Dữ liệu đã cũ",
  lagging: "Ghi nhận chậm",
  incomplete: "Thiếu mã tin đăng",
  ga4_missing: "Chưa có số liệu GA4",
  ga4_divergence: "Lệch số liệu GA4",
};

function textOf<T extends string>(
  table: Record<T, string>,
  code: string,
): string {
  return Object.hasOwn(table, code) ? table[code as T] : UNKNOWN_TEXT;
}

export function statusReasonText(reason: UserStatusReason): string {
  return STATUS_REASON_TEXT[reason] ?? UNKNOWN_TEXT;
}

export function serviceHealthText(code: string): string {
  return textOf(SERVICE_HEALTH_TEXT, code);
}

export function trackingStatusText(code: string): string {
  return textOf(TRACKING_STATUS_TEXT, code);
}

export function trackingReasonText(code: string): string {
  return textOf(TRACKING_REASON_TEXT, code);
}
