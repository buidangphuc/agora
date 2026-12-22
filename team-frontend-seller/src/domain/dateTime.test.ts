// @vitest-environment node
import { afterEach, describe, expect, it, vi } from "vitest";

import { formatDate, formatDateTime, formatNumericDate } from "./dateTime";

const AT = "2026-01-01T18:30:00Z";

afterEach(() => vi.unstubAllEnvs());

describe("Vietnam-time helper", () => {
  it.each(["UTC", "America/Los_Angeles", "Asia/Ho_Chi_Minh"])(
    "formats the same instant the same way on a %s host",
    (tz) => {
      vi.stubEnv("TZ", tz);
      expect(formatDateTime(AT)).toBe("01:30:00 2/1/2026");
      expect(formatDate(AT)).toBe("2/1/2026");
      expect(formatNumericDate(AT)).toBe("02/01/2026");
    },
  );
});
