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

const admin = { id: "u-a", name: "Admin", scopes: ["staff.manage"] };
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
    const res = await createLabelerAction({ identifier: "lan@example.com" });
    expect(createLabeler).toHaveBeenCalledTimes(1);
    expect(createLabeler).toHaveBeenCalledWith({
      identifier: "lan@example.com",
    });
    expect(res.ok).toBe(true);
    expect(res.ok && res.data).toEqual({
      identifier: "lan@example.com",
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

    const res = await createLabelerAction({ identifier: "lan@example.com" });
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
    const second = await createLabelerAction({ identifier: "lan@example.com" });
    expect(createLabeler).toHaveBeenCalledTimes(1);
    expect(second.ok && second.data.oneTimePassword).toBe(SECRET);
  });

  it("rejects a duplicate identifier (Eval admin UI: A duplicate username is rejected)", async () => {
    vi.mocked(createLabeler).mockResolvedValue({ status: "already_exists" });
    const res = await createLabelerAction({ identifier: "lan@example.com" });
    expect(res.ok).toBe(false);
    expect(JSON.stringify(res)).toContain("Tài khoản đã tồn tại");
    expect(JSON.stringify(res)).not.toContain(SECRET);
    expect(res).not.toHaveProperty("data");
  });

  it("refuses an invalid identifier (Eval admin UI: An invalid username is refused)", async () => {
    for (const identifier of [
      "",
      "   ",
      "ab",
      "labeler.one",
      "Bad Name!",
      "UPPER",
      "tên.việt",
    ]) {
      const res = await createLabelerAction({ identifier });
      expect(res.ok).toBe(false);
      expect(fieldsOf(res)).toContain("identifier");
    }
    expect(createLabeler).not.toHaveBeenCalled();
  });

  it("refuses a non-string identifier (Eval admin UI: An invalid username is refused)", async () => {
    const res = await createLabelerAction({
      identifier: undefined,
    } as unknown as { identifier: string });
    expect(res.ok).toBe(false);
    expect(fieldsOf(res)).toContain("identifier");
    expect(createLabeler).not.toHaveBeenCalled();
  });

  it("accepts a phone number and an email address (Eval admin UI: Username length boundaries are accepted)", async () => {
    const phone = "0912 345 678";
    const email = "lan@example.com";
    const r1 = await createLabelerAction({ identifier: phone });
    const r2 = await createLabelerAction({ identifier: email });
    expect(r1.ok).toBe(true);
    expect(r2.ok).toBe(true);
    expect(createLabeler).toHaveBeenCalledTimes(2);
    expect(createLabeler).toHaveBeenNthCalledWith(1, { identifier: phone });
    expect(createLabeler).toHaveBeenNthCalledWith(2, { identifier: email });
  });

  it("marks the identifier field with the words of a duplicate", async () => {
    vi.mocked(createLabeler).mockResolvedValue({
      status: "already_exists",
      words: "Số điện thoại này đã có tài khoản.",
    });
    const res = await createLabelerAction({ identifier: "lan@example.com" });
    expect(res).toMatchObject({
      fieldErrors: { identifier: "Số điện thoại này đã có tài khoản." },
    });
  });

  it("maps invalid argument and unavailable (Eval admin UI: A gateway field error or outage is shown without a password)", async () => {
    vi.mocked(createLabeler).mockResolvedValue({
      status: "invalid",
      field: "identifier",
    });
    const inv = await createLabelerAction({ identifier: "lan@example.com" });
    expect(inv.ok).toBe(false);
    expect(fieldsOf(inv)).toContain("identifier");
    expect(JSON.stringify(inv)).not.toContain(SECRET);

    vi.mocked(createLabeler).mockResolvedValue({ status: "unavailable" });
    const down = await createLabelerAction({ identifier: "lan@example.com" });
    expect(down.ok).toBe(false);
    expect(fieldsOf(down)).toEqual([]);
    expect(down.ok === false && down.error.length).toBeGreaterThan(0);
    expect(JSON.stringify(down)).not.toContain(SECRET);

    vi.mocked(createLabeler).mockRejectedValue(new Error("boom"));
    const thrown = await createLabelerAction({ identifier: "lan@example.com" });
    expect(thrown.ok).toBe(false);
  });

  it("refuses non-admin accounts (Eval admin UI: A labeler cannot create labelers)", async () => {
    vi.mocked(getPrincipal).mockReturnValue(labeler);
    const res = await createLabelerAction({ identifier: "lan@example.com" });
    expect(res.ok).toBe(false);
    expect(createLabeler).not.toHaveBeenCalled();
  });

  it("redirects an anonymous caller to login (Eval admin UI: A labeler cannot create labelers)", async () => {
    vi.mocked(getPrincipal).mockReturnValue(null);
    await expect(
      createLabelerAction({ identifier: "lan@example.com" }),
    ).rejects.toThrow("NEXT_REDIRECT");
    expect(createLabeler).not.toHaveBeenCalled();
  });
});
