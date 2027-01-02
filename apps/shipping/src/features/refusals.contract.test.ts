import { readFileSync } from "node:fs";
import { join } from "node:path";

import { Code, ConnectError } from "@connectrpc/connect";
import { ErrorInfo } from "@fe-platform/contract/errors";
import { refusalText } from "@fe-platform/contract/views/refusals";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { loginAction } from "@/features/auth/actions";
import { changePasswordAction } from "@/features/auth/changePasswordActions";
import { moveParcelAction } from "@/features/parcels/actions";
import { makeClients } from "@/lib/clients";

vi.mock("@/lib/clients", () => ({ makeClients: vi.fn() }));
vi.mock("next/cache", () => ({ revalidatePath: vi.fn() }));
vi.mock("next/headers", () => ({
  cookies: vi.fn(),
  headers: () => new Headers(),
}));
vi.mock("@/lib/session", () => ({
  sessions: { requireSession: vi.fn().mockResolvedValue("token") },
  shippingSession: {},
  hasViewScope: () => true,
  setMustChangePassword: vi.fn(),
  enter: vi.fn(),
  canEdit: vi.fn().mockResolvedValue(true),
  attempt: async (
    _path: string,
    call: (clients: unknown) => Promise<unknown>,
  ) => {
    try {
      return { ok: true, value: await call(makeClients()) };
    } catch {
      return { ok: false, code: "invalid" };
    }
  },
}));

interface RefusalRow {
  domain: string;
  reason: string;
  code: keyof typeof Code;
  audience: string[];
}

const table: RefusalRow[] = JSON.parse(
  readFileSync(
    join(__dirname, "../../../../contracts/testdata/refusal-reasons.json"),
    "utf8",
  ),
);
const rows = table.filter((row) => row.audience.includes("shipping"));

const refused = (row: RefusalRow) =>
  new ConnectError("raw server text", Code[row.code], undefined, [
    new ErrorInfo({ reason: row.reason, domain: row.domain }),
  ]);

async function loginText(err: ConnectError) {
  vi.mocked(makeClients).mockReturnValue({
    auth: { login: vi.fn().mockRejectedValue(err) },
  } as never);
  const form = new FormData();
  form.set("identifier", "0912345678");
  form.set("password", "pass1234");
  const res = await loginAction({ ok: false }, form);
  return res.error ?? "";
}

async function passwordText(err: ConnectError) {
  vi.mocked(makeClients).mockReturnValue({
    auth: { changePassword: vi.fn().mockRejectedValue(err) },
  } as never);
  const res = await changePasswordAction({
    oldPassword: "old-pass-1",
    newPassword: "new-pass-1",
    confirmPassword: "new-pass-1",
  });
  return res.ok ? "" : (Object.values(res.fieldErrors ?? {})[0] ?? res.error);
}

async function moveText(err: ConnectError) {
  vi.mocked(makeClients).mockReturnValue({
    logistics: { moveParcel: vi.fn().mockRejectedValue(err) },
  } as never);
  const res = await moveParcelAction({
    code: "P1",
    requestKey: "k",
    note: "",
    toState: 2,
    reason: 0,
    expectedVersion: 1,
  });
  return res.ok ? "" : (res.words ?? res.problem);
}

const shownBy: Record<string, (err: ConnectError) => Promise<string>> = {
  ACCOUNT_LOCKED: loginText,
  LOGIN_BACKOFF: loginText,
  CURRENT_PASSWORD_WRONG: passwordText,
  PASSWORD_LENGTH_INVALID: passwordText,
  PASSWORD_UNCHANGED: passwordText,
  PARCEL_MOVES_COUNT: moveText,
  PARCEL_NOTE_LENGTH: moveText,
};

beforeEach(() => vi.clearAllMocks());

describe("refusal reasons the services send to the shipping app", () => {
  it("are all shown somewhere", () => {
    expect(rows.map((row) => row.reason).sort()).toEqual(
      Object.keys(shownBy).sort(),
    );
  });

  it.each(rows)("$reason has its own text", async (row) => {
    expect(await shownBy[row.reason](refused(row))).toBe(
      refusalText(refused(row), "shipping"),
    );
  });
});
