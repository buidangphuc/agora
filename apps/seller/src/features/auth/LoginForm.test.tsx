import { render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("./actions", () => ({ loginAction: vi.fn() }));

import { LoginForm } from "./LoginForm";

afterEach(() => vi.unstubAllEnvs());

describe("seller LoginForm", () => {
  it("sends a visitor without an account to the buyer app's register page", () => {
    vi.stubEnv("NEXT_PUBLIC_BUYER_APP_URL", "https://shop.example.com");
    render(<LoginForm returnUrl="/seller/orders" />);
    expect(screen.getByRole("link", { name: "Đăng ký ngay" })).toHaveAttribute(
      "href",
      "https://shop.example.com/register",
    );
  });

  it("sends a seller who forgot the password to the buyer app", () => {
    vi.stubEnv("NEXT_PUBLIC_BUYER_APP_URL", "https://shop.example.com");
    render(<LoginForm />);
    expect(
      screen.getByRole("link", { name: "Quên mật khẩu?" }),
    ).toHaveAttribute("href", "https://shop.example.com/forgot-password");
  });

  it("speaks to a seller, not to a shopper", () => {
    render(<LoginForm />);
    expect(screen.queryByText(/mua sắm/)).toBeNull();
    expect(
      screen.getByText("Đăng nhập để quản lý gian hàng của bạn."),
    ).toBeInTheDocument();
  });
});
