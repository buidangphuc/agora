import { NextRequest } from "next/server";
import { afterEach, describe, expect, it, vi } from "vitest";

import { logAccess } from "./access-log";

afterEach(() => vi.restoreAllMocks());

function logged(path: string): string {
  const log = vi.spyOn(console, "log").mockImplementation(() => {});
  logAccess(new NextRequest(`http://localhost:3004${path}`), "req-1");
  return log.mock.calls.flat().join(" ");
}

describe("access log", () => {
  it("never writes a parcel code", () => {
    expect(logged("/parcels/CC123456")).toBe(
      "GET /parcels/[code] request_id=req-1",
    );
  });

  it("never writes the query, which holds the search", () => {
    expect(logged("/parcels?search=order-42")).toBe(
      "GET /parcels request_id=req-1",
    );
  });
});
