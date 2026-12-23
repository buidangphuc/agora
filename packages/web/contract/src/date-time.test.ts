import { afterEach, describe, expect, it, vi } from "vitest";

import {
  formatDate,
  formatDateTime,
  formatNumericDate,
  parseVnDateTimeLocal,
  toVnDateTimeLocal,
} from "./date-time";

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

describe("Vietnam time in a datetime-local field", () => {
  it.each(["UTC", "America/Los_Angeles", "Asia/Ho_Chi_Minh"])(
    "reads and writes the typed value as Vietnam time on a %s host",
    (tz) => {
      vi.stubEnv("TZ", tz);
      expect(parseVnDateTimeLocal("2026-11-01T08:00")?.toISOString()).toBe(
        "2026-11-01T01:00:00.000Z",
      );
      for (const typed of [
        "2026-11-01T08:00",
        "2026-11-01T00:30",
        "2026-11-01T23:30",
        "2026-03-08T02:30",
      ]) {
        const at = parseVnDateTimeLocal(typed);
        expect(at && toVnDateTimeLocal(at)).toBe(typed);
      }
    },
  );

  it.each([
    "",
    "2026-11-01",
    "2026-11-01 08:00",
    "2026-11-01T08:00:00",
    "2026-11-01T08:00Z",
    "2026-13-40T99:99",
  ])("rejects %j", (raw) => {
    expect(parseVnDateTimeLocal(raw)).toBeNull();
  });

  it("writes an unreadable instant as an empty field", () => {
    expect(toVnDateTimeLocal("soon")).toBe("");
  });
});
