import { beforeEach, describe, expect, it, vi } from "vitest";

import { getPrincipal } from "@/lib/gateway/session";
import {
  archiveStaffGroup,
  createStaff,
  createStaffGroup,
  endStaff,
  resetStaffPassword,
  restoreStaff,
  setOwner,
  setStaffGroups,
  updateStaffGroup,
} from "@/lib/gateway/staff";

import {
  archiveGroupAction,
  createGroupAction,
  createStaffAction,
  endStaffAction,
  resetStaffPasswordAction,
  restoreStaffAction,
  setOwnerAction,
  setStaffGroupsAction,
  updateGroupAction,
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
  updateStaffGroup: vi.fn(),
  archiveStaffGroup: vi.fn(),
  endStaff: vi.fn(),
  restoreStaff: vi.fn(),
  resetStaffPassword: vi.fn(),
  setOwner: vi.fn(),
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
  updateGroupAction({
    groupId: "g-1",
    name: "Đội voucher",
    description: "",
    permissions: ["voucher.view"],
  }),
  archiveGroupAction("g-1"),
  endStaffAction("u-1"),
  restoreStaffAction("u-1"),
  resetStaffPasswordAction("u-1"),
  setOwnerAction({ userId: "u-1", owner: true }),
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
    for (const write of [
      updateStaffGroup,
      archiveStaffGroup,
      endStaff,
      restoreStaff,
      resetStaffPassword,
      setOwner,
    ]) {
      expect(write).not.toHaveBeenCalled();
    }
  });

  it("names both reasons an owner cannot step down", async () => {
    vi.mocked(getPrincipal).mockReturnValue({
      id: "o",
      name: "o",
      scopes: ["staff.manage"],
    });
    vi.mocked(setOwner).mockResolvedValue({ status: "failed_precondition" });
    expect(await setOwnerAction({ userId: "o", owner: false })).toEqual({
      ok: false,
      error:
        "Không thể thôi làm chủ sàn: sàn phải luôn còn ít nhất một chủ sàn đang hoạt động, và tài khoản có mua hoặc bán hàng không chuyển được thành nhân viên.",
    });
  });

  it("sends a guest to the login page", async () => {
    vi.mocked(getPrincipal).mockReturnValue(null);
    for (const call of calls()) {
      await expect(call).rejects.toThrow("NEXT_REDIRECT");
    }
    expect(createStaff).not.toHaveBeenCalled();
  });
});
