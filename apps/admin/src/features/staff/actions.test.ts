import { beforeEach, describe, expect, it, vi } from "vitest";

import { getPrincipal } from "@/lib/gateway/session";
import {
  archiveStaffGroup,
  createStaff,
  createStaffGroup,
  endStaff,
  resetStaffPassword,
  listStaffGroups,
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
  listStaffGroups: vi.fn(),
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
    basePermissions: ["voucher.view"],
    shownMemberCount: 0,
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

  it("changes nothing when the group is not the one the form showed", async () => {
    vi.mocked(getPrincipal).mockReturnValue({
      id: "o",
      name: "o",
      scopes: ["staff.manage"],
    });
    vi.mocked(updateStaffGroup).mockResolvedValue({ status: "ok" });
    const shown = {
      id: "g-1",
      name: "Đội voucher",
      description: "",
      permissions: ["voucher.edit", "voucher.view"],
      memberCount: 3,
    };
    const save = (permissions: string[]) =>
      updateGroupAction({
        groupId: "g-1",
        name: "Đội voucher",
        description: "",
        permissions,
        basePermissions: ["voucher.view", "voucher.edit"],
        shownMemberCount: 3,
      });
    const stale = {
      ok: false,
      error: "Nhóm vừa được người khác sửa. Hãy tải lại trang rồi thử lại.",
    };
    for (const [groups, permissions] of [
      [[{ ...shown, permissions: ["voucher.view"] }], ["voucher.view"]],
      [[], ["voucher.view"]],
      [[{ ...shown, memberCount: 4 }], ["voucher.view"]],
    ] as const) {
      vi.mocked(listStaffGroups).mockResolvedValue({
        status: "ok",
        groups: groups.map((g) => ({ ...g })),
      });
      expect(await save([...permissions])).toEqual(stale);
    }
    expect(updateStaffGroup).not.toHaveBeenCalled();

    vi.mocked(listStaffGroups).mockResolvedValue({
      status: "ok",
      groups: [{ ...shown, memberCount: 4 }],
    });
    expect(await save(["voucher.edit", "voucher.view"])).toEqual({
      ok: true,
      data: null,
    });
    expect(updateStaffGroup).toHaveBeenCalledTimes(1);
  });

  it("sends a guest to the login page", async () => {
    vi.mocked(getPrincipal).mockReturnValue(null);
    for (const call of calls()) {
      await expect(call).rejects.toThrow("NEXT_REDIRECT");
    }
    expect(createStaff).not.toHaveBeenCalled();
  });
});
