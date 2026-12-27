import { violations } from "@fe-platform/ui/testing/axe";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { CreateGroupForm } from "./CreateGroupForm";
import { createGroupAction } from "./actions";

vi.mock("./actions", () => ({ createGroupAction: vi.fn() }));

const box = (name: string) => screen.getByRole("checkbox", { name });

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(createGroupAction).mockResolvedValue({ ok: true, data: null });
});

describe("CreateGroupForm", () => {
  it("edit ticks view", async () => {
    const user = userEvent.setup();
    render(<CreateGroupForm />);
    expect(
      screen.queryByRole("checkbox", { name: /Quản lý nhân viên/ }),
    ).toBeNull();
    await user.click(box("Tạo và sửa voucher"));
    expect(box("Xem voucher")).toBeChecked();
    await user.click(box("Xem voucher"));
    expect(box("Tạo và sửa voucher")).not.toBeChecked();
    await user.click(box("Tạo và sửa voucher"));
    await user.type(screen.getByLabelText("Tên nhóm"), "Đội voucher");
    expect(await violations(document.body)).toEqual([]);
    await user.click(screen.getByRole("button", { name: "Tạo nhóm" }));
    expect(createGroupAction).toHaveBeenCalledWith({
      name: "Đội voucher",
      description: "",
      permissions: ["voucher.edit", "voucher.view"],
    });
  });

  it("asks before a sensitive permission is ticked", async () => {
    const user = userEvent.setup();
    render(
      <CreateGroupForm
        permissions={[
          {
            name: "payout.decide",
            label: "Duyệt rút tiền",
            area: "finance",
            view: "",
            ownerOnly: false,
            sensitive: true,
          },
        ]}
      />,
    );
    const sensitive = "Duyệt rút tiền (nhạy cảm)";
    await user.click(box(sensitive));
    expect(await violations(document.body)).toEqual([]);
    await user.click(screen.getByRole("button", { name: "Huỷ" }));
    expect(box(sensitive)).not.toBeChecked();
    await user.click(box(sensitive));
    await user.click(screen.getByRole("button", { name: "Cấp quyền" }));
    expect(box(sensitive)).toBeChecked();
  });

  it("suspending a shop asks for a confirmation", async () => {
    const user = userEvent.setup();
    render(<CreateGroupForm />);
    const suspend = "Tạm dừng cửa hàng (nhạy cảm)";
    await user.click(box(suspend));
    expect(box(suspend)).not.toBeChecked();
    await user.click(screen.getByRole("button", { name: "Cấp quyền" }));
    expect(box(suspend)).toBeChecked();
    expect(box("Xem cửa hàng")).toBeChecked();
  });

  it("a taken name is shown beside the field", async () => {
    vi.mocked(createGroupAction).mockResolvedValue({
      ok: false,
      error: "Dữ liệu không hợp lệ",
      fieldErrors: { name: "Tên nhóm đã được dùng" },
    });
    const user = userEvent.setup();
    render(<CreateGroupForm />);
    await user.type(screen.getByLabelText("Tên nhóm"), "Đội voucher");
    await user.click(box("Xem voucher"));
    await user.click(screen.getByRole("button", { name: "Tạo nhóm" }));
    expect(screen.getByLabelText("Tên nhóm")).toHaveAccessibleDescription(
      "Tên nhóm đã được dùng",
    );
    expect(screen.getByLabelText("Tên nhóm")).toHaveValue("Đội voucher");
    expect(box("Xem voucher")).toBeChecked();
  });
});
