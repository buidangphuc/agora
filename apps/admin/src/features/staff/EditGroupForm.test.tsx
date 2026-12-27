import { violations } from "@fe-platform/ui/testing/axe";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { EditGroupForm } from "./EditGroupForm";
import { archiveGroupAction, updateGroupAction } from "./actions";

const push = vi.fn();
vi.mock("next/navigation", () => ({ useRouter: () => ({ push }) }));
vi.mock("./actions", () => ({
  updateGroupAction: vi.fn(),
  archiveGroupAction: vi.fn(),
}));

const group = {
  id: "g-1",
  name: "Đội voucher",
  description: "",
  permissions: ["voucher.edit", "voucher.view"],
  memberCount: 3,
};
const AGAIN = "3 người sẽ phải đăng nhập lại.";
const box = (name: string) => screen.getByRole("checkbox", { name });

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(updateGroupAction).mockResolvedValue({ ok: true, data: null });
  vi.mocked(archiveGroupAction).mockResolvedValue({ ok: true, data: null });
});

describe("EditGroupForm", () => {
  it("says how many people must sign in again", async () => {
    const user = userEvent.setup();
    render(<EditGroupForm group={group} />);
    await user.click(box("Tạo và sửa voucher"));
    await user.click(screen.getByRole("button", { name: "Lưu thay đổi" }));
    expect(screen.getByText(AGAIN)).toBeInTheDocument();
    expect(updateGroupAction).not.toHaveBeenCalled();
    expect(await violations(document.body)).toEqual([]);
    await user.click(screen.getByRole("button", { name: /^Xác nhận/ }));
    expect(updateGroupAction).toHaveBeenCalledWith({
      groupId: "g-1",
      name: "Đội voucher",
      description: "",
      permissions: ["voucher.view"],
      basePermissions: ["voucher.edit", "voucher.view"],
      shownMemberCount: 3,
    });
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("shows that somebody else changed the group", async () => {
    const changed =
      "Nhóm vừa được người khác sửa. Hãy tải lại trang rồi thử lại.";
    vi.mocked(updateGroupAction).mockResolvedValue({
      ok: false,
      error: changed,
    });
    const user = userEvent.setup();
    render(<EditGroupForm group={group} />);
    await user.click(box("Xem chiến dịch"));
    await user.click(screen.getByRole("button", { name: "Lưu thay đổi" }));
    expect(screen.getByText(changed)).toBeInTheDocument();
    expect(updateGroupAction).toHaveBeenCalledWith(
      expect.objectContaining({
        basePermissions: ["voucher.edit", "voucher.view"],
        shownMemberCount: 3,
      }),
    );
    expect(screen.queryByText("Đã lưu nhóm.")).toBeNull();
  });

  it("saves at once when no right is taken away", async () => {
    const user = userEvent.setup();
    render(<EditGroupForm group={group} />);
    await user.click(box("Xem chiến dịch"));
    await user.click(screen.getByRole("button", { name: "Lưu thay đổi" }));
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(updateGroupAction).toHaveBeenCalledTimes(1);
  });

  it("asks before the group is archived", async () => {
    const user = userEvent.setup();
    render(<EditGroupForm group={group} />);
    await user.click(screen.getByRole("button", { name: "Lưu trữ nhóm" }));
    expect(screen.getByText(AGAIN)).toBeInTheDocument();
    expect(archiveGroupAction).not.toHaveBeenCalled();
    await user.click(screen.getByRole("button", { name: /^Xác nhận/ }));
    expect(archiveGroupAction).toHaveBeenCalledWith("g-1");
    expect(push).toHaveBeenCalledWith("/admin/staff/groups");
  });
});
