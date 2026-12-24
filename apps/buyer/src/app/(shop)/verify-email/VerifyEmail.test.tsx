import { act, render, screen } from "@testing-library/react";
import { type ReactNode, StrictMode, useEffect } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { AnalyticsProvider } from "@/features/tracking/AnalyticsProvider";
import { setupUser } from "@/test/user";
import { readConsent } from "@fe-platform/analytics/consent";

vi.mock("./actions", () => ({ confirmEmailAction: vi.fn() }));
vi.mock("@fe-platform/analytics/consent", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@fe-platform/analytics/consent")>()),
  readConsent: vi.fn(),
}));

import { VerifyEmail } from "./VerifyEmail";
import { confirmEmailAction } from "./actions";

const TOKEN = "tok-Secret_1";
const CONFIRM = { name: "Xác nhận email" };
const INVALID = /không còn hiệu lực/;

beforeEach(() => {
  vi.clearAllMocks();
  Reflect.deleteProperty(window, "dataLayer");
  window.history.replaceState(null, "", `/verify-email#token=${TOKEN}`);
});
afterEach(() => {
  vi.unstubAllGlobals();
  window.history.replaceState(null, "", "/");
});

describe("VerifyEmail", () => {
  it("removes the token from the address and waits for the button", async () => {
    render(
      <StrictMode>
        <VerifyEmail />
      </StrictMode>,
    );
    expect(window.location.href).toBe(`${window.location.origin}/verify-email`);
    expect(confirmEmailAction).not.toHaveBeenCalled();
    expect(screen.getByRole("button", CONFIRM)).toBeEnabled();

    vi.mocked(confirmEmailAction).mockResolvedValue("confirmed");
    await setupUser().click(screen.getByRole("button", CONFIRM));
    expect(confirmEmailAction).toHaveBeenCalledTimes(1);
    expect(confirmEmailAction).toHaveBeenCalledWith(TOKEN);
    expect(
      await screen.findByText(/Email đã được xác nhận/),
    ).toBeInTheDocument();
    expect(screen.queryByRole("button", CONFIRM)).toBeNull();
  });

  it("tells a router that patches history later about the clean address", () => {
    window.history.replaceState(
      { __NA: true },
      "",
      `/verify-email#token=${TOKEN}`,
    );
    const learned: unknown[] = [];
    function Router({ children }: { children: ReactNode }) {
      useEffect(() => {
        const original = window.history.replaceState;
        window.history.replaceState = (data, unused, url) => {
          if (!data?.__NA) learned.push(url);
          original.call(window.history, data, unused, url);
        };
        return () => {
          window.history.replaceState = original;
        };
      }, []);
      return children;
    }
    const { unmount } = render(
      <Router>
        <VerifyEmail />
      </Router>,
    );
    expect(learned).toEqual(["/verify-email"]);
    expect(window.location.hash).toBe("");
    unmount();
  });

  it("a missing or refused token shows one message", async () => {
    window.history.replaceState(null, "", "/verify-email");
    const { unmount } = render(<VerifyEmail />);
    expect(screen.getByText(INVALID)).toBeInTheDocument();
    expect(screen.queryByRole("button", CONFIRM)).toBeNull();
    expect(
      screen.getByRole("link", { name: "Bảo mật tài khoản" }),
    ).toHaveAttribute("href", "/account/security");
    unmount();

    window.history.replaceState(null, "", `/verify-email#token=${TOKEN}`);
    vi.mocked(confirmEmailAction).mockResolvedValue("invalid");
    render(<VerifyEmail />);
    await setupUser().click(screen.getByRole("button", CONFIRM));
    expect(await screen.findByText(INVALID)).toBeInTheDocument();
    expect(screen.queryByRole("button", CONFIRM)).toBeNull();
    expect(
      screen.getByRole("link", { name: "Bảo mật tài khoản" }),
    ).toHaveAttribute("href", "/account/security");
  });

  it("an outage keeps the button for another try", async () => {
    vi.mocked(confirmEmailAction).mockResolvedValue("failed");
    render(<VerifyEmail />);
    await setupUser().click(screen.getByRole("button", CONFIRM));
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Chưa xác nhận được email. Vui lòng thử lại.",
    );
    expect(screen.getByRole("button", CONFIRM)).toBeEnabled();
  });

  it("takes the token of a second link that is opened in the same tab", async () => {
    vi.mocked(confirmEmailAction).mockResolvedValue("invalid");
    render(<VerifyEmail />);
    await setupUser().click(screen.getByRole("button", CONFIRM));
    await screen.findByText(INVALID);

    act(() => {
      window.history.replaceState(null, "", "/verify-email#token=second");
      window.dispatchEvent(new HashChangeEvent("hashchange"));
    });
    expect(window.location.hash).toBe("");
    await setupUser().click(screen.getByRole("button", CONFIRM));
    expect(confirmEmailAction).toHaveBeenLastCalledWith("second");
  });

  it("no dataLayer entry and no beacon holds the token", async () => {
    vi.mocked(readConsent).mockReturnValue({
      analytics: true,
      marketing: true,
      personalization: true,
    } as never);
    const fetchMock = vi.fn().mockResolvedValue({ status: 204 });
    const sendBeacon = vi.fn();
    vi.stubGlobal("fetch", fetchMock);
    vi.stubGlobal("navigator", { ...window.navigator, sendBeacon });
    vi.mocked(confirmEmailAction).mockResolvedValue("confirmed");
    render(
      <AnalyticsProvider>
        <VerifyEmail />
      </AnalyticsProvider>,
    );
    await setupUser().click(screen.getByRole("button", CONFIRM));
    const pushed = JSON.stringify(window.dataLayer);
    expect(pushed).toContain("/verify-email");
    expect(pushed).not.toContain(TOKEN);
    expect(JSON.stringify(fetchMock.mock.calls)).not.toContain(TOKEN);
    expect(JSON.stringify(sendBeacon.mock.calls)).not.toContain(TOKEN);
  });
});
