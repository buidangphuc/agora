// @vitest-environment node
import { beforeEach, describe, expect, it, vi } from "vitest";

const getPrincipal = vi.hoisted(() => vi.fn());
const getToken = vi.hoisted(() => vi.fn());
const fetchCockpit = vi.hoisted(() => vi.fn());
vi.mock("@/lib/gateway/session", () => ({ getPrincipal, getToken }));
vi.mock("@/lib/gateway/cockpit", () => ({ fetchCockpit }));

import { GET } from "./metrics/route";

beforeEach(() => {
  getPrincipal.mockReset();
  getToken.mockReset();
  fetchCockpit.mockReset();
  getToken.mockReturnValue("tok");
  fetchCockpit.mockResolvedValue({ status: "ok", data: { ok: true } });
});

describe("api admin scope guard", () => {
  it("denies a labeler on admin api routes (Labeling UI: A labeler calling an admin API route is denied)", async () => {
    getPrincipal.mockReturnValue({
      id: "l1",
      name: "lab",
      scopes: ["eval.label"],
    });
    const res = await GET();
    expect(res.status).toBe(403);
    expect(fetchCockpit).not.toHaveBeenCalled();
  });

  it("denies an account without insight.view (Labeling UI: A labeler calling an admin API route is denied)", async () => {
    getPrincipal.mockReturnValue({
      id: "b1",
      name: "b",
      scopes: ["order.read", "admin"],
    });
    const res = await GET();
    expect(res.status).toBe(403);
    expect(fetchCockpit).not.toHaveBeenCalled();
  });

  it("still serves an admin (Labeling UI: A labeler calling an admin API route is denied)", async () => {
    getPrincipal.mockReturnValue({
      id: "a1",
      name: "root",
      scopes: ["insight.view", "eval.label"],
    });
    const res = await GET();
    expect(res.status).toBe(200);
    expect(fetchCockpit).toHaveBeenCalledTimes(1);
  });
});
