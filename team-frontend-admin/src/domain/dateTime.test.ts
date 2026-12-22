// @vitest-environment node
import { afterEach, describe, expect, it, vi } from "vitest";

import {
  formatVnCampaignTime,
  formatVnClock,
  formatVnDayFirst,
  formatVnMinutes,
  formatVnSeconds,
  toVnDateTimeLocal,
} from "./dateTime";

const AT = "2026-01-01T18:30:05Z";

afterEach(() => vi.unstubAllEnvs());

describe("Vietnam-time helper", () => {
  it.each(["UTC", "America/Los_Angeles", "Asia/Ho_Chi_Minh"])(
    "formats the same instant the same way on a %s host",
    (tz) => {
      vi.stubEnv("TZ", tz);
      expect(formatVnSeconds(AT)).toBe("2026-01-02 01:30:05");
      expect(formatVnMinutes(AT)).toBe("2026-01-02 01:30");
      expect(formatVnClock(AT)).toBe("01:30:05");
      expect(formatVnDayFirst(AT)).toBe("02/01/2026 01:30");
      expect(formatVnCampaignTime(AT)).toContain("01:30");
      expect(toVnDateTimeLocal(AT)).toBe("2026-01-02T01:30");
    },
  );

  it("keeps an unreadable value out of the formatted output", () => {
    expect(formatVnSeconds("")).toBe("");
    expect(formatVnSeconds("soon")).toBe("soon");
    expect(formatVnClock("soon")).toBeNull();
    expect(formatVnDayFirst("soon")).toBeNull();
    expect(formatVnCampaignTime("soon")).toBeNull();
    expect(toVnDateTimeLocal("soon")).toBe("");
  });
});
