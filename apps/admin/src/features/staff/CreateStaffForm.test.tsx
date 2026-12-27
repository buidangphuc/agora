import { violations } from "@fe-platform/ui/testing/axe";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { CreateStaffForm } from "./CreateStaffForm";
import { createStaffAction } from "./actions";

vi.mock("./actions", () => ({ createStaffAction: vi.fn() }));

const groups = [{ id: "g-1", name: "Đội voucher" }];
const SECRET = "Zx9-one-time-secret";

async function submit() {
  const user = userEvent.setup();
  const view = render(<CreateStaffForm groups={groups} />);
  await user.type(
    screen.getByLabelText("Số điện thoại hoặc email"),
    "lan@example.com",
  );
  await user.type(screen.getByLabelText("Tên hiển thị"), "Lan");
  await user.click(screen.getByRole("checkbox", { name: "Đội voucher" }));
  await user.click(screen.getByRole("button", { name: "Thêm nhân viên" }));
  return view;
}

beforeEach(() => vi.clearAllMocks());

describe("CreateStaffForm", () => {
  it("shows the one-time password once", async () => {
    vi.mocked(createStaffAction).mockResolvedValue({
      ok: true,
      data: { oneTimePassword: SECRET },
    });
    await submit();
    expect(createStaffAction).toHaveBeenCalledWith({
      identifier: "lan@example.com",
      displayName: "Lan",
      groupIds: ["g-1"],
    });
    expect(screen.getAllByText(SECRET)).toHaveLength(1);
    expect(screen.getByTestId("one-time-password")).toHaveTextContent(SECRET);
    expect(screen.getByText(/giao cho nhân viên/)).toBeInTheDocument();
    expect(window.location.href).not.toContain(SECRET);
    expect(screen.getByLabelText("Tên hiển thị")).toHaveValue("");
    expect(await violations(document.body)).toEqual([]);
  });

  it("a taken identifier is shown beside the field", async () => {
    vi.mocked(createStaffAction).mockResolvedValue({
      ok: false,
      error: "Dữ liệu không hợp lệ",
      fieldErrors: { identifier: "Tài khoản đã tồn tại" },
    });
    await submit();
    expect(
      screen.getByLabelText("Số điện thoại hoặc email"),
    ).toHaveAccessibleDescription("Tài khoản đã tồn tại");
    expect(screen.getByLabelText("Số điện thoại hoặc email")).toHaveValue(
      "lan@example.com",
    );
    expect(screen.getByLabelText("Tên hiển thị")).toHaveValue("Lan");
    expect(
      screen.getByRole("checkbox", { name: "Đội voucher" }),
    ).toBeChecked();
    expect(await violations(document.body)).toEqual([]);
  });
});
