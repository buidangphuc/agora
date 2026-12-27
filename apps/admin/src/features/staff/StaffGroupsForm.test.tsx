import { violations } from "@fe-platform/ui/testing/axe";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { StaffGroupsForm } from "./StaffGroupsForm";
import { setStaffGroupsAction } from "./actions";

vi.mock("./actions", () => ({ setStaffGroupsAction: vi.fn() }));

const groups = [
  { id: "g-1", name: "Đội voucher" },
  { id: "g-2", name: "Đội chiến dịch" },
];

async function change(name: string) {
  const user = userEvent.setup();
  render(
    <StaffGroupsForm
      userId="u-1"
      memberName="Lan"
      current={[groups[0] as (typeof groups)[number]]}
      groups={groups}
    />,
  );
  await user.click(screen.getByRole("button", { name: "Đổi nhóm của Lan" }));
  await user.click(screen.getByRole("checkbox", { name }));
  return user;
}

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(setStaffGroupsAction).mockResolvedValue({ ok: true, data: null });
});

describe("StaffGroupsForm", () => {
  it("says that taking a group away ends the sign-in", async () => {
    const user = await change("Đội voucher");
    expect(
      screen.getByText("Người này sẽ phải đăng nhập lại"),
    ).toBeInTheDocument();
    expect(await violations(document.body)).toEqual([]);
    await user.click(screen.getByRole("button", { name: "Lưu nhóm" }));
    expect(setStaffGroupsAction).toHaveBeenCalledWith({
      userId: "u-1",
      groupIds: [],
    });
    expect(
      screen.getByText("Người này sẽ phải đăng nhập lại"),
    ).toBeInTheDocument();
  });

  it("says when an added right takes effect", async () => {
    const user = await change("Đội chiến dịch");
    expect(screen.queryByText("Người này sẽ phải đăng nhập lại")).toBeNull();
    await user.click(screen.getByRole("button", { name: "Lưu nhóm" }));
    expect(
      screen.getByText(
        "Quyền mới có hiệu lực trong vòng 15 phút hoặc khi đăng nhập lại.",
      ),
    ).toBeInTheDocument();
  });
});
