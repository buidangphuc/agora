import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { createLabeler } from "@/lib/gateway/eval";
import { getPrincipal } from "@/lib/gateway/session";

import { createLabelerAction } from "./labelerActions";

vi.mock("next/cache", () => ({ revalidatePath: vi.fn() }));
vi.mock("next/navigation", () => ({
  redirect: vi.fn(() => {
    throw new Error("NEXT_REDIRECT");
  }),
}));
vi.mock("@/lib/gateway/session", () => ({
  getPrincipal: vi.fn(),
  getToken: vi.fn(),
}));
vi.mock("@/lib/gateway/eval", () => ({
  createLabeler: vi.fn(),
}));

const admin = { id: "u-a", name: "Admin", scopes: ["admin"] };
const labeler = { id: "u-l", name: "Labeler", scopes: ["eval.label"] };
const SECRET = "Zx9-one-time-secret";

const fieldsOf = (res: unknown) =>
  Object.keys(
    (res as { fieldErrors?: Record<string, string> }).fieldErrors ?? {},
  );

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(getPrincipal).mockReturnValue(admin);
  vi.mocked(createLabeler).mockResolvedValue({
    status: "ok",
    userId: "u-new",
    oneTimePassword: SECRET,
  });
});

afterEach(() => {
  vi.restoreAllMocks();
});

describe("createLabelerAction", () => {
  it("creates a labeler (Eval admin UI: A labeler account is created)", async () => {
    const res = await createLabelerAction({ username: "lan.01" });
    expect(createLabeler).toHaveBeenCalledTimes(1);
    expect(createLabeler).toHaveBeenCalledWith({ username: "lan.01" });
    expect(res.ok).toBe(true);
    expect(res.ok && res.data).toEqual({
      username: "lan.01",
      oneTimePassword: SECRET,
    });
  });

  it("does not persist the one-time password (Eval admin UI: The one-time password is shown once)", async () => {
    const setItem = vi.spyOn(Storage.prototype, "setItem");
    const log = vi.spyOn(console, "log").mockImplementation(() => {});
    const info = vi.spyOn(console, "info").mockImplementation(() => {});
    const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
    const error = vi.spyOn(console, "error").mockImplementation(() => {});
    const { revalidatePath } = await import("next/cache");
    const { redirect } = await import("next/navigation");

    const res = await createLabelerAction({ username: "lan.01" });
    expect(res.ok).toBe(true);

    expect(setItem).not.toHaveBeenCalled();
    expect(window.localStorage.length).toBe(0);
    expect(window.sessionStorage.length).toBe(0);
    expect(document.cookie).not.toContain(SECRET);
    expect(redirect).not.toHaveBeenCalled();
    for (const spy of [log, info, warn, error]) {
      expect(JSON.stringify(spy.mock.calls)).not.toContain(SECRET);
    }
    expect(JSON.stringify(vi.mocked(revalidatePath).mock.calls)).not.toContain(
      SECRET,
    );

    vi.mocked(createLabeler).mockClear();
    const second = await createLabelerAction({ username: "lan.01" });
    expect(createLabeler).toHaveBeenCalledTimes(1);
    expect(second.ok && second.data.oneTimePassword).toBe(SECRET);
  });

  it("rejects a duplicate username (Eval admin UI: A duplicate username is rejected)", async () => {
    vi.mocked(createLabeler).mockResolvedValue({ status: "already_exists" });
    const res = await createLabelerAction({ username: "lan.01" });
    expect(res.ok).toBe(false);
    expect(JSON.stringify(res)).toContain("Tài khoản đã tồn tại");
    expect(JSON.stringify(res)).not.toContain(SECRET);
    expect(res).not.toHaveProperty("data");
  });

  it("refuses an invalid username (Eval admin UI: An invalid username is refused)", async () => {
    for (const username of [
      "",
      "   ",
      "ab",
      "a".repeat(65),
      "Bad Name!",
      "UPPER",
      "tên.việt",
    ]) {
      const res = await createLabelerAction({ username });
      expect(res.ok).toBe(false);
      expect(fieldsOf(res)).toContain("username");
    }
    expect(createLabeler).not.toHaveBeenCalled();
  });

  it("refuses a non-string username (Eval admin UI: An invalid username is refused)", async () => {
    const res = await createLabelerAction({
      username: undefined,
    } as unknown as { username: string });
    expect(res.ok).toBe(false);
    expect(fieldsOf(res)).toContain("username");
    expect(createLabeler).not.toHaveBeenCalled();
  });

  it("accepts usernames of 3 and 64 (Eval admin UI: Username length boundaries are accepted)", async () => {
    const min = "a.-";
    const max = "a".repeat(30) + "0._-" + "z".repeat(30);
    expect(max.length).toBe(64);
    const r1 = await createLabelerAction({ username: min });
    const r2 = await createLabelerAction({ username: max });
    expect(r1.ok).toBe(true);
    expect(r2.ok).toBe(true);
    expect(createLabeler).toHaveBeenCalledTimes(2);
    expect(createLabeler).toHaveBeenNthCalledWith(1, { username: min });
    expect(createLabeler).toHaveBeenNthCalledWith(2, { username: max });
  });

  it("maps invalid argument and unavailable (Eval admin UI: A gateway field error or outage is shown without a password)", async () => {
    vi.mocked(createLabeler).mockResolvedValue({
      status: "invalid",
      field: "username",
    });
    const inv = await createLabelerAction({ username: "lan.01" });
    expect(inv.ok).toBe(false);
    expect(fieldsOf(inv)).toContain("username");
    expect(JSON.stringify(inv)).not.toContain(SECRET);

    vi.mocked(createLabeler).mockResolvedValue({ status: "unavailable" });
    const down = await createLabelerAction({ username: "lan.01" });
    expect(down.ok).toBe(false);
    expect(fieldsOf(down)).toEqual([]);
    expect(down.ok === false && down.error.length).toBeGreaterThan(0);
    expect(JSON.stringify(down)).not.toContain(SECRET);

    vi.mocked(createLabeler).mockRejectedValue(new Error("boom"));
    const thrown = await createLabelerAction({ username: "lan.01" });
    expect(thrown.ok).toBe(false);
  });

  it("refuses non-admin accounts (Eval admin UI: A labeler cannot create labelers)", async () => {
    vi.mocked(getPrincipal).mockReturnValue(labeler);
    const res = await createLabelerAction({ username: "lan.01" });
    expect(res.ok).toBe(false);
    expect(createLabeler).not.toHaveBeenCalled();
  });

  it("redirects an anonymous caller to login (Eval admin UI: A labeler cannot create labelers)", async () => {
    vi.mocked(getPrincipal).mockReturnValue(null);
    await expect(createLabelerAction({ username: "lan.01" })).rejects.toThrow(
      "NEXT_REDIRECT",
    );
    expect(createLabeler).not.toHaveBeenCalled();
  });
});
