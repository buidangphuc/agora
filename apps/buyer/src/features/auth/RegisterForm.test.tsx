import { render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { setupUser } from "@/test/user";

vi.mock("./actions", () => ({ registerAction: vi.fn() }));

import { RegisterForm } from "./RegisterForm";
import { registerAction } from "./actions";

beforeEach(() => vi.clearAllMocks());

async function fillAllButEmail(user: ReturnType<typeof setupUser>) {
  await user.type(screen.getByLabelText(/Số điện thoại/), "0912345678");
  await user.type(screen.getByLabelText(/Mật khẩu/), "pass1234");
  for (const box of screen.getAllByRole("checkbox")) await user.click(box);
}

describe("RegisterForm email", () => {
  it("requires a valid email address", async () => {
    vi.mocked(registerAction).mockResolvedValue({ ok: false });
    const user = setupUser();
    render(<RegisterForm />);
    await fillAllButEmail(user);
    const email = screen.getByLabelText(/^Email/);
    const submit = screen.getByRole("button", { name: "Đăng ký" });
    expect(email).toHaveAttribute("id", "email");
    expect(email).toBeRequired();

    await user.click(submit);
    expect(email).toHaveAttribute("aria-invalid", "true");
    expect(email).toHaveFocus();
    expect(
      screen.getByText("Vui lòng nhập địa chỉ email hợp lệ."),
    ).toBeVisible();

    await user.type(email, "alice@example");
    await user.click(submit);
    expect(email).toHaveAttribute("aria-invalid", "true");
    expect(registerAction).not.toHaveBeenCalled();

    await user.type(email, ".com");
    await user.click(submit);
    expect(registerAction).toHaveBeenCalledTimes(1);
    const sent = vi.mocked(registerAction).mock.calls[0][1];
    expect(sent.get("email")).toBe("alice@example.com");
  });

  it("restores the address after a refused registration", async () => {
    vi.mocked(registerAction).mockResolvedValue({
      ok: false,
      error: "Số điện thoại đã được đăng ký.",
      phone: "0912345678",
      email: "alice@example.com",
    });
    const user = setupUser();
    render(<RegisterForm />);
    await fillAllButEmail(user);
    await user.type(screen.getByLabelText(/^Email/), "alice@example.com");
    await user.click(screen.getByRole("button", { name: "Đăng ký" }));
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Số điện thoại đã được đăng ký.",
    );
    expect(screen.getByLabelText(/^Email/)).toHaveValue("alice@example.com");
    expect(screen.getByLabelText(/Mật khẩu/)).toHaveValue("");
  });
});
