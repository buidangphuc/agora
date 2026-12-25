import { expect, it, vi } from "vitest";

import { UserStatus as Pb } from "@fe-platform/contract/platform/identity/v1/identity_pb";

import { makeClients } from "./client.js";
import { listUsers } from "./users.js";

vi.mock("./client.js", () => ({ makeClients: vi.fn() }));
vi.mock("./session.js", () => ({ getToken: vi.fn(() => "test-token") }));

it("reads USER_STATUS_DELETED as deleted and not as active", async () => {
  const users = [Pb.DELETED, Pb.ACTIVE].map((status, i) => ({
    id: `u${i}`,
    displayName: `name-${i}`,
    loginHint: "",
    roles: ["buyer"],
    status,
  }));
  vi.mocked(makeClients).mockReturnValue({
    accountAdmin: { listUsers: vi.fn().mockResolvedValue({ users }) },
  } as never);
  const res = await listUsers({ query: "" }, "");
  expect(res.status === "ok" && res.users.map((u) => u.status)).toEqual([
    "deleted",
    "active",
  ]);
});
