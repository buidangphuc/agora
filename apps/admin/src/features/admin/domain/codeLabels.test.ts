import { UserStatusReason } from "@fe-platform/contract/platform/identity/v1/identity_pb";
import { describe, expect, it } from "vitest";

import {
  serviceHealthText,
  statusReasonText,
  trackingReasonText,
  trackingStatusText,
} from "./codeLabels";

describe("codes that staff read", () => {
  it.each([
    [UserStatusReason.POLICY_VIOLATION, "Vi phạm chính sách"],
    [UserStatusReason.FRAUD, "Gian lận"],
    [UserStatusReason.COUNTERFEIT, "Hàng giả"],
    [UserStatusReason.ABUSE, "Lạm dụng"],
    [UserStatusReason.SCAM, "Lừa đảo"],
    [UserStatusReason.SPAM, "Spam"],
    [UserStatusReason.OTHER, "Khác"],
    [UserStatusReason.EMPLOYMENT_ENDED, "Đã nghỉ việc"],
    [UserStatusReason.EMPLOYMENT_RESTORED, "Làm việc trở lại"],
    [UserStatusReason.UNSPECIFIED, ""],
    [99 as UserStatusReason, "Không xác định"],
  ])("account status reason %j", (reason, text) => {
    expect(statusReasonText(reason)).toBe(text);
  });

  it.each([
    ["HEALTHY", "Hoạt động tốt"],
    ["DEGRADED", "Suy giảm"],
    ["IDLE", "Không có lưu lượng"],
    ["NO_DATA", "Không có số liệu"],
    ["UNKNOWN", "Không xác định"],
    ["BROKEN", "Không xác định"],
  ])("service health %j", (code, text) => {
    expect(serviceHealthText(code)).toBe(text);
  });

  it.each([
    ["OK", "Ổn định"],
    ["DEGRADED", "Suy giảm"],
    ["MAYBE", "Không xác định"],
  ])("tracking status %j", (code, text) => {
    expect(trackingStatusText(code)).toBe(text);
  });

  it.each([
    ["stale", "Dữ liệu đã cũ"],
    ["lagging", "Ghi nhận chậm"],
    ["incomplete", "Thiếu mã tin đăng"],
    ["ga4_missing", "Chưa có số liệu GA4"],
    ["ga4_divergence", "Lệch số liệu GA4"],
    ["brand_new", "Không xác định"],
  ])("tracking reason %j", (code, text) => {
    expect(trackingReasonText(code)).toBe(text);
  });
});
