import { setupUser } from "@fe-platform/config/test-user";
import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { violations } from "../testing/axe";
import { ErrorState } from "./ErrorState";

describe("ErrorState", () => {
  it("shows the words, the request id and a retry", async () => {
    const user = setupUser();
    const onRetry = vi.fn();
    const { container } = render(
      <ErrorState
        error="Không tải được đơn hàng"
        requestId="req-42"
        onRetry={onRetry}
      />,
    );
    const alert = screen.getByRole("alert");
    expect(alert).toHaveTextContent("Không tải được đơn hàng");
    expect(alert).toHaveTextContent("Mã yêu cầu: req-42");
    await user.click(screen.getByRole("button", { name: "Thử lại" }));
    expect(onRetry).toHaveBeenCalledTimes(1);
    expect(await violations(container)).toEqual([]);
  });

  it("names no request id and offers no retry without them", () => {
    render(<ErrorState error="Không tải được" />);
    expect(screen.getByRole("alert")).not.toHaveTextContent("Mã yêu cầu");
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("shows the retry as busy while it runs", () => {
    render(<ErrorState error="Không tải được" onRetry={vi.fn()} retrying />);
    const button = screen.getByRole("button", { name: "Thử lại" });
    expect(button).toBeDisabled();
    expect(button).toHaveAttribute("aria-busy", "true");
  });
});
