import { violations } from "@fe-platform/ui/testing/axe";
import { act, render, screen, waitFor } from "@testing-library/react";
import { StrictMode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { AnalyticsProvider } from "@/features/tracking/AnalyticsProvider";
import { setupUser } from "@/test/user";
import { readConsent } from "@fe-platform/analytics/consent";

const mocked = vi.hoisted(() => ({ replace: vi.fn(), success: vi.fn() }));

vi.mock("./actions", () => ({ resetPasswordAction: vi.fn() }));
vi.mock("next/navigation", async (importOriginal) => ({
  ...(await importOriginal<typeof import("next/navigation")>()),
  useRouter: () => ({ replace: mocked.replace }),
}));
vi.mock("@fe-platform/ui/adapters/ToastProvider", async (importOriginal) => ({
  ...(await importOriginal<
    typeof import("@fe-platform/ui/adapters/ToastProvider")
  >()),
  useToast: () => ({ success: mocked.success }),
}));
vi.mock("@fe-platform/analytics/consent", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@fe-platform/analytics/consent")>()),
  readConsent: vi.fn(),
}));

import { resetPasswordAction } from "./actions";
import Page from "./page";

const TOKEN = "tok-Secret_1";
const PASSWORD = "n3w-Secret";
const SUBMIT = { name: "Đặt mật khẩu mới" };
const INVALID = /không còn hiệu lực/;

function passwordInput() {
  return screen.getByLabelText(/Mật khẩu mới/);
}

async function setPassword(password: string) {
  const user = setupUser();
  await user.type(passwordInput(), password);
  await user.click(screen.getByRole("button", SUBMIT));
}

beforeEach(() => {
  vi.clearAllMocks();
  Reflect.deleteProperty(window, "dataLayer");
  window.history.replaceState(null, "", `/reset-password#token=${TOKEN}`);
});
afterEach(() => {
  vi.unstubAllGlobals();
  window.history.replaceState(null, "", "/");
});

describe("reset password page", () => {
  it("removes the token from the address and goes to the login page after the reset", async () => {
    vi.mocked(resetPasswordAction).mockResolvedValue("reset");
    const { container } = render(
      <StrictMode>
        <Page />
      </StrictMode>,
    );
    expect(window.location.href).toBe(
      `${window.location.origin}/reset-password`,
    );
    expect(passwordInput()).toHaveAttribute("id", "new-password");
    expect(passwordInput()).toHaveAttribute("autocomplete", "new-password");
    expect(await violations(container)).toEqual([]);

    await setPassword(PASSWORD);
    expect(resetPasswordAction).toHaveBeenCalledTimes(1);
    expect(resetPasswordAction).toHaveBeenCalledWith(TOKEN, PASSWORD);
    await waitFor(() => expect(mocked.replace).toHaveBeenCalledWith("/login"));
    expect(mocked.success).toHaveBeenCalledWith(
      "Đã đặt mật khẩu mới. Vui lòng đăng nhập lại.",
    );
  });

  it("a missing or refused token shows one message with a link to ask again", async () => {
    window.history.replaceState(null, "", "/reset-password");
    const { container, unmount } = render(<Page />);
    const message = screen.getByText(INVALID).textContent;
    const again = { name: "Yêu cầu liên kết mới" };
    expect(screen.getByRole("link", again)).toHaveAttribute(
      "href",
      "/forgot-password",
    );
    expect(screen.queryByRole("button", SUBMIT)).toBeNull();
    expect(await violations(container)).toEqual([]);
    unmount();

    window.history.replaceState(null, "", `/reset-password#token=${TOKEN}`);
    vi.mocked(resetPasswordAction).mockResolvedValue("invalid");
    render(<Page />);
    await setPassword(PASSWORD);
    expect((await screen.findByText(INVALID)).textContent).toBe(message);
    expect(screen.getByRole("link", again)).toHaveAttribute(
      "href",
      "/forgot-password",
    );
    expect(screen.queryByRole("button", SUBMIT)).toBeNull();
    expect(mocked.replace).not.toHaveBeenCalled();
  });

  it("refuses a password under the minimum without a request", async () => {
    render(<Page />);
    await setPassword("abc");
    expect(screen.getByText("Mật khẩu tối thiểu 4 ký tự.")).toBeVisible();
    expect(passwordInput()).toHaveAttribute("aria-invalid", "true");
    expect(passwordInput()).toHaveFocus();
    expect(resetPasswordAction).not.toHaveBeenCalled();
  });

  it("refuses a password over 72 bytes without a request", async () => {
    vi.mocked(resetPasswordAction).mockResolvedValue("reset");
    render(<Page />);
    await setPassword(`${"ắ".repeat(24)}x`);
    expect(
      screen.getByText("Mật khẩu quá dài. Hãy chọn mật khẩu ngắn hơn."),
    ).toBeVisible();
    expect(passwordInput()).toHaveFocus();
    expect(resetPasswordAction).not.toHaveBeenCalled();

    const longest = "ắ".repeat(24);
    await setupUser().clear(passwordInput());
    await setPassword(longest);
    expect(resetPasswordAction).toHaveBeenCalledWith(TOKEN, longest);
  });

  it("an outage keeps the form for another try", async () => {
    vi.mocked(resetPasswordAction).mockResolvedValue("failed");
    render(<Page />);
    await setPassword(PASSWORD);
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Chưa đặt được mật khẩu mới. Vui lòng thử lại.",
    );
    expect(passwordInput()).toHaveValue(PASSWORD);
    expect(screen.getByRole("button", SUBMIT)).toBeEnabled();
    expect(mocked.replace).not.toHaveBeenCalled();
  });

  it("takes the token of a second link that is opened in the same tab", async () => {
    vi.mocked(resetPasswordAction).mockResolvedValue("invalid");
    render(<Page />);
    await setPassword(PASSWORD);
    await screen.findByText(INVALID);

    act(() => {
      window.history.replaceState(null, "", "/reset-password#token=second");
      window.dispatchEvent(new HashChangeEvent("hashchange"));
    });
    expect(window.location.hash).toBe("");
    await setPassword(PASSWORD);
    expect(resetPasswordAction).toHaveBeenLastCalledWith("second", PASSWORD);
  });

  it("no dataLayer entry and no beacon holds the token or the password", async () => {
    vi.mocked(readConsent).mockReturnValue({
      analytics: true,
      marketing: true,
      personalization: true,
    } as never);
    const fetchMock = vi.fn().mockResolvedValue({ status: 204 });
    const sendBeacon = vi.fn();
    vi.stubGlobal("fetch", fetchMock);
    vi.stubGlobal("navigator", { ...window.navigator, sendBeacon });
    vi.mocked(resetPasswordAction).mockResolvedValue("reset");
    render(
      <AnalyticsProvider>
        <Page />
      </AnalyticsProvider>,
    );
    await setPassword(PASSWORD);
    const pushed = JSON.stringify(window.dataLayer);
    expect(pushed).toContain("/reset-password");
    for (const secret of [TOKEN, PASSWORD]) {
      expect(pushed).not.toContain(secret);
      expect(JSON.stringify(fetchMock.mock.calls)).not.toContain(secret);
      expect(JSON.stringify(sendBeacon.mock.calls)).not.toContain(secret);
    }
  });
});
