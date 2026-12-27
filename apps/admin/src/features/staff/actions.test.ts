import { beforeEach, describe, expect, it, vi } from "vitest";

import { getPrincipal } from "@/lib/gateway/session";
import {
  createStaff,
  createStaffGroup,
  setStaffGroups,
} from "@/lib/gateway/staff";

import {
  createGroupAction,
  createStaffAction,
  setStaffGroupsAction,
} from "./actions";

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
vi.mock("@/lib/gateway/staff", () => ({
  createStaff: vi.fn(),
  createStaffGroup: vi.fn(),
  setStaffGroups: vi.fn(),
}));

const calls = () => [
  createStaffAction({
    identifier: "lan@example.com",
    displayName: "Lan",
    groupIds: [],
  }),
  setStaffGroupsAction({ userId: "u-1", groupIds: [] }),
  createGroupAction({
    name: "Đội voucher",
    description: "",
    permissions: ["voucher.view"],
  }),
];

beforeEach(() => vi.clearAllMocks());

describe("staff actions", () => {
  it("only the owner may call the actions", async () => {
    vi.mocked(getPrincipal).mockReturnValue({
      id: "s",
      name: "s",
      scopes: ["voucher.view", "voucher.edit", "admin"],
    });
    for (const res of await Promise.all(calls())) {
      expect(res).toEqual({ ok: false, error: "Không có quyền" });
    }
    expect(createStaff).not.toHaveBeenCalled();
    expect(createStaffGroup).not.toHaveBeenCalled();
    expect(setStaffGroups).not.toHaveBeenCalled();
  });

  it("sends a guest to the login page", async () => {
    vi.mocked(getPrincipal).mockReturnValue(null);
    for (const call of calls()) {
      await expect(call).rejects.toThrow("NEXT_REDIRECT");
    }
    expect(createStaff).not.toHaveBeenCalled();
  });
});
