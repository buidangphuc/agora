import { render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { setupUser } from "@/test/user";

const toast = vi.hoisted(() => ({
  success: vi.fn(),
  error: vi.fn(),
  info: vi.fn(),
}));
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => toast,
}));
vi.mock("./actions", () => ({
  setEmailAction: vi.fn(),
  resendEmailAction: vi.fn(),
}));

import { EmailBlock } from "./EmailBlock";
import { resendEmailAction, setEmailAction } from "./actions";

const OLD = "old@example.com";
const NEW = "new@example.com";
const RESEND = { name: "Gửi lại link xác nhận" };

beforeEach(() => vi.clearAllMocks());

async function change(email: string, password: string) {
  const user = setupUser();
  await user.type(screen.getByLabelText(/Email mới/), email);
  if (password) {
    await user.type(screen.getByLabelText(/Mật khẩu hiện tại/), password);
  }
  await user.click(screen.getByRole("button", { name: "Lưu email" }));
}

describe("EmailBlock", () => {
  it("shows no, a pending and a confirmed address", () => {
    const { rerender } = render(<EmailBlock email="" pendingEmail="" />);
    expect(screen.getByText("Bạn chưa có địa chỉ email.")).toBeInTheDocument();
    expect(screen.queryByRole("button", RESEND)).toBeNull();

    rerender(<EmailBlock email="" pendingEmail={NEW} />);
    expect(screen.queryByText("Bạn chưa có địa chỉ email.")).toBeNull();
    expect(screen.getByText(NEW)).toBeInTheDocument();
    expect(screen.getByText("Chờ xác nhận")).toBeInTheDocument();
    expect(screen.queryByText("Đã xác nhận")).toBeNull();
    expect(screen.getByRole("button", RESEND)).toBeInTheDocument();

    rerender(<EmailBlock email={OLD} pendingEmail={NEW} />);
    expect(screen.getByText(OLD)).toBeInTheDocument();
    expect(screen.getByText("Đã xác nhận")).toBeInTheDocument();
    expect(screen.getByText(NEW)).toBeInTheDocument();
    expect(screen.getByRole("button", RESEND)).toBeInTheDocument();

    rerender(<EmailBlock email={OLD} pendingEmail="" />);
    expect(screen.getByText("Đã xác nhận")).toBeInTheDocument();
    expect(screen.queryByText("Chờ xác nhận")).toBeNull();
    expect(screen.queryByRole("button", RESEND)).toBeNull();
  });

  it.each([
    ["for a wrong password", "Mật khẩu không đúng."],
    ["for an invalid address", "Email hoặc mật khẩu không hợp lệ."],
    [
      "for too many mails",
      "Bạn đã yêu cầu quá nhiều email. Vui lòng thử lại sau.",
    ],
  ])("a refused change %s", async (_reason, error) => {
    vi.mocked(setEmailAction).mockResolvedValue({ ok: false, error });
    render(<EmailBlock email={OLD} pendingEmail="" />);
    await change(NEW, "pw");
    expect(setEmailAction).toHaveBeenCalledWith(NEW, "pw");
    expect(await screen.findByRole("alert")).toHaveTextContent(error);
    expect(screen.getByText(OLD)).toBeInTheDocument();
    expect(screen.getByLabelText(/Email mới/)).toHaveValue(NEW);
    expect(screen.getByLabelText(/Mật khẩu hiện tại/)).toHaveValue("");
  });

  it("asks for a valid address and the password before it calls the server", async () => {
    render(<EmailBlock email={OLD} pendingEmail="" />);
    await change("new@example", "");
    expect(
      screen.getByText("Vui lòng nhập địa chỉ email hợp lệ."),
    ).toBeVisible();
    expect(screen.getByText("Vui lòng nhập mật khẩu.")).toBeVisible();
    expect(setEmailAction).not.toHaveBeenCalled();
  });

  it("an accepted change clears the form and reports the mail", async () => {
    vi.mocked(setEmailAction).mockResolvedValue({ ok: true });
    render(<EmailBlock email={OLD} pendingEmail="" />);
    await change(NEW, "pw");
    expect(toast.success).toHaveBeenCalledWith(
      "Đã gửi link xác nhận đến email của bạn.",
    );
    expect(screen.getByLabelText(/Email mới/)).toHaveValue("");
    expect(screen.getByLabelText(/Mật khẩu hiện tại/)).toHaveValue("");
  });

  it("sends the link again and reports a refusal", async () => {
    const user = setupUser();
    vi.mocked(resendEmailAction).mockResolvedValueOnce({ ok: true });
    render(<EmailBlock email="" pendingEmail={NEW} />);
    await user.click(screen.getByRole("button", RESEND));
    expect(toast.success).toHaveBeenCalledWith(
      "Đã gửi link xác nhận đến email của bạn.",
    );
    vi.mocked(resendEmailAction).mockResolvedValueOnce({
      ok: false,
      error: "Bạn đã yêu cầu quá nhiều email. Vui lòng thử lại sau.",
    });
    await user.click(screen.getByRole("button", RESEND));
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "quá nhiều email",
    );
  });
});
