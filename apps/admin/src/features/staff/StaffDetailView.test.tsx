import { violations } from "@fe-platform/ui/testing/axe";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import type { StaffMemberView } from "@/lib/gateway/staff";

import { StaffDetailView } from "./StaffDetailView";
import { endStaffAction, resetStaffPasswordAction } from "./actions";

vi.mock("./actions", () => ({
  setStaffGroupsAction: vi.fn(),
  endStaffAction: vi.fn(),
  restoreStaffAction: vi.fn(),
  resetStaffPasswordAction: vi.fn(),
  setOwnerAction: vi.fn(),
}));

const member = (over: Partial<StaffMemberView> = {}): StaffMemberView => ({
  userId: "u-1",
  displayName: "Lan",
  loginHint: "l***@example.com",
  status: "active",
  groups: [{ id: "g-1", name: "Đội voucher" }],
  lastLoginAt: "",
  isOwner: false,
  employmentEnded: false,
  ...over,
});

const ALL = [
  "Đổi nhóm",
  "Cấp mật khẩu mới",
  "Cho nghỉ việc",
  "Khôi phục",
  "Đặt làm chủ sàn",
  "Thôi làm chủ sàn",
];

function offered(over: Partial<StaffMemberView>, selfId = "owner-1") {
  const view = render(
    <StaffDetailView member={member(over)} groups={[]} selfId={selfId} />,
  );
  const names = ALL.filter((name) =>
    screen.queryByRole("button", { name: new RegExp(`^${name}`) }),
  );
  view.unmount();
  return names;
}

beforeEach(() => vi.clearAllMocks());

describe("StaffDetailView", () => {
  it("offers only what the server accepts", () => {
    expect(offered({})).toEqual([
      "Đổi nhóm",
      "Cấp mật khẩu mới",
      "Cho nghỉ việc",
      "Đặt làm chủ sàn",
    ]);
    expect(offered({ status: "banned", employmentEnded: true })).toEqual([
      "Khôi phục",
    ]);
    expect(offered({ isOwner: true })).toEqual([
      "Cấp mật khẩu mới",
      "Thôi làm chủ sàn",
    ]);
    expect(offered({ isOwner: true }, "u-1")).toEqual(["Thôi làm chủ sàn"]);
  });

  it("links to the audit log of this person", async () => {
    render(<StaffDetailView member={member()} groups={[]} selfId="owner-1" />);
    expect(
      screen.getByRole("link", { name: "Lịch sử thay đổi của người này" }),
    ).toHaveAttribute("href", "/admin/audit?target_type=user&target_id=u-1");
    expect(await violations(document.body)).toEqual([]);
  });

  it("asks before the employment ends", async () => {
    vi.mocked(endStaffAction).mockResolvedValue({ ok: true, data: null });
    const user = userEvent.setup();
    render(<StaffDetailView member={member()} groups={[]} selfId="owner-1" />);
    await user.click(screen.getByRole("button", { name: "Cho nghỉ việc" }));
    expect(
      screen.getByText("1 người sẽ phải đăng nhập lại."),
    ).toBeInTheDocument();
    expect(endStaffAction).not.toHaveBeenCalled();
    expect(await violations(document.body)).toEqual([]);
    await user.click(screen.getByRole("button", { name: /^Xác nhận/ }));
    expect(endStaffAction).toHaveBeenCalledWith("u-1");
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("shows the new password once", async () => {
    vi.mocked(resetStaffPasswordAction).mockResolvedValue({
      ok: true,
      data: { oneTimePassword: "secret-once" },
    });
    const user = userEvent.setup();
    render(<StaffDetailView member={member()} groups={[]} selfId="owner-1" />);
    await user.click(screen.getByRole("button", { name: "Cấp mật khẩu mới" }));
    await user.click(screen.getByRole("button", { name: /^Xác nhận/ }));
    expect(screen.getByTestId("one-time-password")).toHaveTextContent(
      "secret-once",
    );
    expect(screen.queryByRole("dialog")).toBeNull();
  });
});
