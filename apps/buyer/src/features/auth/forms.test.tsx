import { violations } from "@fe-platform/ui/testing/axe";
import { fireEvent, render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { setupUser } from "@/test/user";
import type { CredentialState } from "@fe-platform/session/credentials";

// Drive the forms through controllable stand-ins for the form-action hooks.
const mocked = vi.hoisted(() => ({
  state: { ok: false } as {
    ok: boolean;
    error?: string;
    fields?: object;
    identifier?: string;
  },
  pending: false,
  action: vi.fn(),
}));

vi.mock("react", async (importOriginal) => ({
  ...(await importOriginal<typeof import("react")>()),
  useActionState: (_action: unknown, _initial: CredentialState) => [
    mocked.state,
    mocked.action,
  ],
}));
vi.mock("react-dom", async (importOriginal) => ({
  ...(await importOriginal<typeof import("react-dom")>()),
  useFormStatus: () => ({ pending: mocked.pending }),
}));
vi.mock("./actions", () => ({ loginAction: vi.fn(), registerAction: vi.fn() }));

import { LoginForm } from "./LoginForm";
import { RegisterForm } from "./RegisterForm";

beforeEach(() => {
  mocked.state = { ok: false };
  mocked.pending = false;
  mocked.action.mockClear();
});

function submit(): boolean {
  const form = document.querySelector("form");
  if (!form) throw new Error("no form");
  // fireEvent returns false when a handler called preventDefault().
  return fireEvent.submit(form);
}

describe("LoginForm", () => {
  it("links to the page that asks for a reset link", () => {
    render(<LoginForm />);
    expect(
      screen.getByRole("link", { name: "Quên mật khẩu?" }),
    ).toHaveAttribute("href", "/forgot-password");
  });

  it("blocks an empty identifier, shows help, marks it invalid and focuses it", () => {
    render(<LoginForm />);
    const identifier = screen.getByLabelText(/Số điện thoại hoặc email/);
    expect(submit()).toBe(false);
    expect(
      screen.getByText("Vui lòng nhập số điện thoại hoặc email."),
    ).toBeVisible();
    expect(identifier).toHaveAttribute("aria-invalid", "true");
    expect(identifier).toHaveFocus();
    expect(mocked.action).not.toHaveBeenCalled();
  });

  it("lets a filled form through (the server action runs)", async () => {
    const user = setupUser();
    render(<LoginForm />);
    await user.type(screen.getByLabelText(/Số điện thoại hoặc email/), "alice");
    await user.type(screen.getByLabelText(/Mật khẩu/), "secret");
    // React 19 always preventDefaults a form whose action is a function (it
    // runs the action instead), so assert on validation feedback, not the
    // event's default-prevented flag.
    submit();
    expect(mocked.action).toHaveBeenCalledTimes(1);
    expect(screen.queryByText("Vui lòng nhập mật khẩu.")).toBeNull();
    expect(
      screen.queryByText("Vui lòng nhập số điện thoại hoặc email."),
    ).toBeNull();
  });

  it("is pending, busy and inert while the action runs", () => {
    mocked.pending = true;
    render(<LoginForm />);
    const button = screen.getByRole("button", { name: "Đăng nhập" });
    expect(button).toHaveAttribute("aria-busy", "true");
    expect(button).toBeDisabled();
  });

  it("shows wrong credentials in an alert and keeps the form on the page", () => {
    mocked.state = {
      ok: false,
      error: "Số điện thoại, email hoặc mật khẩu không chính xác.",
    };
    render(<LoginForm />);
    const alert = screen.getByRole("alert");
    expect(alert).toHaveTextContent(
      "Số điện thoại, email hoặc mật khẩu không chính xác.",
    );
  });

  it("keeps the typed identifier and clears the password after a failure", async () => {
    const user = setupUser();
    const { rerender } = render(<LoginForm />);
    await user.type(screen.getByLabelText(/Số điện thoại hoặc email/), "alice");
    await user.type(screen.getByLabelText(/Mật khẩu/), "wrong");

    mocked.state = {
      ok: false,
      error: "Số điện thoại, email hoặc mật khẩu không chính xác.",
      identifier: "alice",
    };
    rerender(<LoginForm />);

    expect(screen.getByLabelText(/Số điện thoại hoặc email/)).toHaveValue(
      "alice",
    );
    expect(screen.getByLabelText(/Mật khẩu/)).toHaveValue("");
  });

  it("restores the submitted identifier even if the form was reset", () => {
    const { rerender } = render(<LoginForm />);
    const identifier = screen.getByLabelText(
      /Số điện thoại hoặc email/,
    ) as HTMLInputElement;
    identifier.value = "";
    mocked.state = { ok: false, error: "Sai.", identifier: "bob" };
    rerender(<LoginForm />);
    expect(identifier).toHaveValue("bob");
  });

  it("keeps an identifier typed before hydration (the input is uncontrolled)", () => {
    render(<LoginForm />);
    const identifier = screen.getByLabelText(/Số điện thoại hoặc email/);
    expect(identifier).not.toHaveAttribute("value");
  });

  it("preserves the field names and links to register", () => {
    render(<LoginForm />);
    expect(screen.getByLabelText(/Số điện thoại hoặc email/)).toHaveAttribute(
      "name",
      "identifier",
    );
    expect(screen.getByLabelText(/Mật khẩu/)).toHaveAttribute(
      "name",
      "password",
    );
    expect(screen.getByRole("link", { name: "Đăng ký ngay" })).toHaveAttribute(
      "href",
      "/register",
    );
  });
});

describe("RegisterForm", () => {
  it("enforces the minimum lengths before submit", async () => {
    const user = setupUser();
    render(<RegisterForm />);
    await user.type(screen.getByLabelText(/Số điện thoại/), "0912");
    await user.type(screen.getByLabelText(/Mật khẩu/), "123");
    expect(submit()).toBe(false);
    expect(
      screen.getByText("Vui lòng nhập số điện thoại di động Việt Nam hợp lệ."),
    ).toBeVisible();
    expect(screen.getByText("Mật khẩu tối thiểu 4 ký tự.")).toBeVisible();
    expect(screen.getByLabelText(/Số điện thoại/)).toHaveAttribute(
      "aria-invalid",
      "true",
    );
    expect(screen.getByLabelText(/Mật khẩu/)).toHaveAttribute(
      "aria-invalid",
      "true",
    );
    expect(mocked.action).not.toHaveBeenCalled();
  });

  it("refuses a password over 72 bytes", async () => {
    const user = setupUser();
    render(<RegisterForm />);
    await user.type(screen.getByLabelText(/Mật khẩu/), "ệ".repeat(25));
    expect(submit()).toBe(false);
    expect(
      screen.getByText("Mật khẩu quá dài. Hãy chọn mật khẩu ngắn hơn."),
    ).toBeVisible();
    expect(mocked.action).not.toHaveBeenCalled();
  });

  it("keeps role, button text and the field names e2e relies on", () => {
    render(<RegisterForm />);
    expect(screen.getByLabelText("Loại tài khoản")).toHaveAttribute(
      "name",
      "role",
    );
    expect(screen.getByRole("button", { name: "Đăng ký" })).toBeInTheDocument();
  });

  it("shows a taken phone number against the field", () => {
    mocked.state = {
      ok: false,
      error: "Số điện thoại đã được đăng ký.",
      fields: { phone: "Số điện thoại đã được đăng ký." },
    };
    render(<RegisterForm />);
    expect(screen.getByText("Số điện thoại đã được đăng ký.")).toBeVisible();
    expect(screen.getByLabelText(/Số điện thoại/)).toHaveAttribute(
      "aria-invalid",
      "true",
    );
  });
});

describe("RegisterForm legal acceptance", () => {
  async function fillCredentials(user: ReturnType<typeof setupUser>) {
    await user.type(screen.getByLabelText(/Số điện thoại/), "0912345678");
    await user.type(screen.getByLabelText(/Mật khẩu/), "pass1234");
  }

  it("[Unchecked box blocks submission] shows two unchecked checkboxes named acceptTerms and acceptPrivacy", () => {
    render(<RegisterForm />);
    const terms = screen.getByRole("checkbox", { name: /Điều khoản sử dụng/ });
    const privacy = screen.getByRole("checkbox", {
      name: /Chính sách bảo mật/,
    });
    expect(terms).not.toBeChecked();
    expect(privacy).not.toBeChecked();
    expect(terms).toHaveAttribute("name", "acceptTerms");
    expect(privacy).toHaveAttribute("name", "acceptPrivacy");
  });

  it("[Unchecked box blocks submission] each checkbox links its page in a new tab", () => {
    render(<RegisterForm />);
    const t = document.querySelector('a[href="/dieu-khoan-su-dung"]');
    const p = document.querySelector('a[href="/chinh-sach-bao-mat"]');
    expect(t).toHaveAttribute("target", "_blank");
    expect(p).toHaveAttribute("target", "_blank");
  });

  it("[Unchecked box blocks submission] Terms unchecked blocks the submit and flags that box", async () => {
    const user = setupUser();
    render(<RegisterForm />);
    await fillCredentials(user);
    await user.click(
      screen.getByRole("checkbox", { name: /Chính sách bảo mật/ }),
    );
    expect(submit()).toBe(false);
    expect(
      screen.getByRole("checkbox", { name: /Điều khoản sử dụng/ }),
    ).toHaveAttribute("aria-invalid", "true");
    expect(
      screen.getByRole("checkbox", { name: /Chính sách bảo mật/ }),
    ).not.toHaveAttribute("aria-invalid", "true");
    expect(
      screen.getByText(/đồng ý/i, { selector: "p, span, div" }),
    ).toBeVisible();
  });

  it("[Unchecked box blocks submission] Privacy unchecked blocks the submit and flags that box", async () => {
    const user = setupUser();
    render(<RegisterForm />);
    await fillCredentials(user);
    await user.click(
      screen.getByRole("checkbox", { name: /Điều khoản sử dụng/ }),
    );
    expect(submit()).toBe(false);
    expect(
      screen.getByRole("checkbox", { name: /Chính sách bảo mật/ }),
    ).toHaveAttribute("aria-invalid", "true");
  });

  it("[Registering with both boxes checked records two consents] both checked raises no acceptance error", async () => {
    const user = setupUser();
    render(<RegisterForm />);
    await fillCredentials(user);
    await user.click(
      screen.getByRole("checkbox", { name: /Điều khoản sử dụng/ }),
    );
    await user.click(
      screen.getByRole("checkbox", { name: /Chính sách bảo mật/ }),
    );
    submit();
    for (const box of screen.getAllByRole("checkbox")) {
      expect(box).not.toHaveAttribute("aria-invalid", "true");
    }
  });

  it("[A stale version is reported to the user] shows the server message", () => {
    mocked.state = {
      ok: false,
      error:
        "Điều khoản đã được cập nhật. Vui lòng tải lại trang và đồng ý lại.",
    };
    render(<RegisterForm />);
    expect(
      screen.getByText(
        "Điều khoản đã được cập nhật. Vui lòng tải lại trang và đồng ý lại.",
      ),
    ).toBeVisible();
  });
});

describe("forms keep returnUrl on cross links (frontend-login-return)", () => {
  const RU = "/listing/abc?variant=v2";

  it("forms keep returnUrl on cross links: login form submits it and links to register with it", () => {
    render(<LoginForm returnUrl={RU} />);
    const hidden = document.querySelector(
      'form input[name="returnUrl"]',
    ) as HTMLInputElement | null;
    expect(hidden).not.toBeNull();
    expect(hidden?.type).toBe("hidden");
    expect(hidden?.value).toBe(RU);
    expect(screen.getByRole("link", { name: "Đăng ký ngay" })).toHaveAttribute(
      "href",
      `/register?returnUrl=${encodeURIComponent(RU)}`,
    );
  });

  it("forms keep returnUrl on cross links: register form submits it and links to login with it", () => {
    render(<RegisterForm returnUrl={RU} />);
    const hidden = document.querySelector(
      'form input[name="returnUrl"]',
    ) as HTMLInputElement | null;
    expect(hidden).not.toBeNull();
    expect(hidden?.type).toBe("hidden");
    expect(hidden?.value).toBe(RU);
    expect(
      screen.getByRole("link", { name: "Đăng nhập ngay" }),
    ).toHaveAttribute("href", `/login?returnUrl=${encodeURIComponent(RU)}`);
  });

  it("forms without returnUrl keep plain cross links and submit no target", () => {
    const { unmount } = render(<LoginForm />);
    expect(screen.getByRole("link", { name: "Đăng ký ngay" })).toHaveAttribute(
      "href",
      "/register",
    );
    const h = document.querySelector('form input[name="returnUrl"]');
    expect((h as HTMLInputElement | null)?.value ?? "").toBe("");
    unmount();
    render(<RegisterForm />);
    expect(
      screen.getByRole("link", { name: "Đăng nhập ngay" }),
    ).toHaveAttribute("href", "/login");
  });
});

describe("login and register accessibility", () => {
  it.each([
    ["login", LoginForm],
    ["register", RegisterForm],
  ])(
    "the %s form has no axe violations, empty, refused and failed",
    async (_name, Form) => {
      const { rerender } = render(<Form />);
      expect(await violations(document.body)).toEqual([]);

      submit();
      expect(
        document.querySelectorAll("[aria-invalid=true]").length,
      ).toBeGreaterThan(0);
      expect(await violations(document.body)).toEqual([]);

      mocked.state = {
        ok: false,
        error: "Không thành công.",
        identifier: "bob",
      };
      rerender(<Form />);
      expect(screen.getByRole("alert")).toHaveTextContent("Không thành công.");
      expect(await violations(document.body)).toEqual([]);
    },
  );
});
