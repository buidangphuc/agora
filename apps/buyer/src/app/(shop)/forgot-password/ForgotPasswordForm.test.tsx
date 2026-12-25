import { violations } from "@fe-platform/ui/testing/axe";
import { render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { setupUser } from "@/test/user";

vi.mock("./actions", () => ({ requestResetAction: vi.fn() }));

import { requestResetAction } from "./actions";
import { ACCOUNT_FIELD } from "./field";
import Page from "./page";

const SUBMIT = { name: "Gửi liên kết đặt lại" };
const SENT = /đã gửi liên kết đặt lại mật khẩu/;

function accountInput() {
  return screen.getByRole("textbox", { name: new RegExp(ACCOUNT_FIELD.label) });
}

async function ask(account: string) {
  const user = setupUser();
  await user.type(accountInput(), account);
  await user.click(screen.getByRole("button", SUBMIT));
}

beforeEach(() => vi.clearAllMocks());

describe("forgot password page", () => {
  it("shows the confirmation with the way out for an account without an address", async () => {
    vi.mocked(requestResetAction).mockImplementation(async (_prev, data) => ({
      status: "sent",
      account: String(data.get(ACCOUNT_FIELD.name)),
    }));
    const { container } = render(<Page />);
    expect(accountInput()).toHaveAttribute("id", ACCOUNT_FIELD.name);
    await ask("alice");
    const confirmation = await screen.findByText(SENT);
    expect(confirmation).toHaveTextContent(
      /Nếu tài khoản có email đã xác nhận/,
    );
    expect(confirmation).toHaveTextContent(/15 phút/);
    expect(confirmation).toHaveTextContent(/yêu cầu lại/);
    expect(confirmation).toHaveTextContent(
      /chưa có email đã xác nhận.*liên hệ bộ phận hỗ trợ/,
    );
    expect(confirmation).not.toHaveTextContent("alice");
    expect(await violations(container)).toEqual([]);
  });

  it("asks for the account before it sends", async () => {
    vi.mocked(requestResetAction).mockResolvedValue({
      status: "missing",
      account: "",
    });
    render(<Page />);
    await setupUser().click(screen.getByRole("button", SUBMIT));
    expect(await screen.findByText(ACCOUNT_FIELD.missing)).toBeVisible();
    expect(accountInput()).toHaveAttribute("aria-invalid", "true");
    expect(screen.queryByText(SENT)).toBeNull();
  });

  it("a failed request keeps the name for another try", async () => {
    vi.mocked(requestResetAction).mockResolvedValue({
      status: "failed",
      account: "alice",
    });
    render(<Page />);
    await ask("alice");
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Chưa gửi được yêu cầu. Vui lòng thử lại sau ít phút.",
    );
    expect(accountInput()).toHaveValue("alice");
    expect(screen.queryByText(SENT)).toBeNull();
  });

  it("leads back to the login page", () => {
    render(<Page />);
    expect(
      screen.getByRole("link", { name: "Quay lại đăng nhập" }),
    ).toHaveAttribute("href", "/login");
  });
});
