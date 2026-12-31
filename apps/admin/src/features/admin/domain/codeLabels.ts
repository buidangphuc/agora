export type AccountStatusReason =
  | "policy_violation"
  | "fraud"
  | "counterfeit"
  | "abuse"
  | "scam"
  | "spam"
  | "other"
  | "employment_ended"
  | "employment_restored";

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

export const STATUS_REASON_TEXT: Record<AccountStatusReason, string> = {
  policy_violation: "Vi phạm chính sách",
  fraud: "Gian lận",
  counterfeit: "Hàng giả",
  abuse: "Lạm dụng",
  scam: "Lừa đảo",
  spam: "Spam",
  other: "Khác",
  employment_ended: "Đã nghỉ việc",
  employment_restored: "Làm việc trở lại",
};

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

export function statusReasonText(code: string): string {
  return code ? textOf(STATUS_REASON_TEXT, code) : "";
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
