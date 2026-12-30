import { NextRequest } from "next/server";
import { afterEach, describe, expect, it, vi } from "vitest";

import { logAccess } from "./access-log";

describe("logAccess", () => {
  afterEach(() => vi.restoreAllMocks());

  it("keeps the customer id out of the log", () => {
    const log = vi.spyOn(console, "log").mockImplementation(() => {});

    logAccess(
      new NextRequest("http://admin.test/admin/customers/u-secret-1?_rsc=a"),
      "r1",
    );

    expect(log).toHaveBeenCalledWith(
      "GET /admin/customers/[userId] request_id=r1",
    );
    expect(String(log.mock.calls)).not.toContain("u-secret-1");
  });
});
