// @vitest-environment node
import { Code, ConnectError } from "@connectrpc/connect";
import { afterEach, describe, expect, it, vi } from "vitest";

import { suggest } from "@/lib/gateway/listings";

import { GET } from "./route";

vi.mock("@/lib/gateway/listings", () => ({ suggest: vi.fn() }));

const get = (q: string) =>
  GET(new Request(`http://localhost/api/suggest?q=${encodeURIComponent(q)}`));

afterEach(() => vi.restoreAllMocks());

describe("GET /api/suggest", () => {
  it("returns the suggestions of the gateway", async () => {
    vi.mocked(suggest).mockResolvedValue(["áo khoác"] as never);
    const res = await get("ao");
    expect(res.status).toBe(200);
    expect(await res.json()).toEqual({ suggestions: ["áo khoác"] });
  });

  it("answers 502 and logs the kind of the error without the query", async () => {
    const log = vi.spyOn(console, "error").mockImplementation(() => {});
    vi.mocked(suggest).mockRejectedValue(
      new ConnectError("no answer for bí mật", Code.Unavailable),
    );
    const res = await get("bí mật");
    expect(res.status).toBe(502);
    expect(await res.json()).toEqual({ suggestions: [] });
    const line = log.mock.calls.flat().map(String).join(" ");
    expect(line).toContain("unavailable");
    expect(line).not.toContain("bí mật");
  });
});
