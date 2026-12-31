import { describe, expect, it } from "vitest";

import {
  serviceHealthText,
  statusReasonText,
  trackingReasonText,
  trackingStatusText,
} from "./codeLabels";

describe("codes that staff read", () => {
  it.each([
    ["policy_violation", "Vi phạm chính sách"],
    ["fraud", "Gian lận"],
    ["counterfeit", "Hàng giả"],
    ["abuse", "Lạm dụng"],
    ["scam", "Lừa đảo"],
    ["spam", "Spam"],
    ["other", "Khác"],
    ["employment_ended", "Đã nghỉ việc"],
    ["employment_restored", "Làm việc trở lại"],
    ["", ""],
    ["brand_new", "Không xác định"],
    ["toString", "Không xác định"],
  ])("account status reason %j", (code, text) => {
    expect(statusReasonText(code)).toBe(text);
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
