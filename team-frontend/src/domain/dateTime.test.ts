// @vitest-environment node
import { afterEach, describe, expect, it, vi } from "vitest";

import {
  endOfVietnamDay,
  formatDate,
  formatDateTime,
  formatDayMonth,
  formatNumericDate,
  formatTime,
} from "./dateTime";

const AT = "2026-01-01T18:30:00Z";

afterEach(() => vi.unstubAllEnvs());

describe("Vietnam-time helper", () => {
  it.each(["UTC", "America/Los_Angeles", "Asia/Ho_Chi_Minh"])(
    "formats the same instant the same way on a %s host",
    (tz) => {
      vi.stubEnv("TZ", tz);
      expect(formatDateTime(AT)).toBe("01:30:00 2/1/2026");
      expect(formatDate(AT)).toBe("2/1/2026");
      expect(formatTime(AT)).toBe("01:30");
      expect(formatNumericDate(AT)).toBe("02/01/2026");
      expect(formatDayMonth(AT)).toBe("02/01");
    },
  );

  it("ends a Vietnam day at 23:59:59 local time", () => {
    expect(formatDateTime(endOfVietnamDay(2026, 1, 2))).toBe(
      "23:59:59 2/1/2026",
    );
  });
});
