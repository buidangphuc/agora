import { describe, expect, it } from "vitest";

import { parseOrderFilters, parseReturnFilters } from "./orderFilters";

describe("order filters", () => {
  it("reads days as days of Asia/Ho_Chi_Minh, the end day included", () => {
    const { filters, error } = parseOrderFilters({
      from: "2026-12-01",
      to: "2026-12-02",
    });
    expect(error).toBeUndefined();
    expect(filters.createdFrom?.toISOString()).toBe("2026-11-30T17:00:00.000Z");
    expect(filters.createdTo?.toISOString()).toBe("2026-12-02T17:00:00.000Z");
  });

  it("refuses a bad day, a reversed period and an unknown status", () => {
    expect(parseOrderFilters({ from: "2026-02-30" }).error).toBe("date");
    expect(
      parseOrderFilters({ from: "2026-12-02", to: "2026-12-01" }).error,
    ).toBe("period");
    expect(parseOrderFilters({ status: "evil" }).error).toBe("status");
  });

  it("starts the queue on the waiting returns", () => {
    expect(parseReturnFilters({}).status).toBe("pending");
    expect(parseReturnFilters({ status: "evil" }).status).toBe("pending");
  });
});
