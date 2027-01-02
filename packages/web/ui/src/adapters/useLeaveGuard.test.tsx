import { fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { useLeaveGuard } from "./useLeaveGuard";

function Page({ dirty }: { dirty: boolean }) {
  useLeaveGuard(dirty);
  return <a href="/other">leave</a>;
}

function closeTab() {
  const event = new Event("beforeunload", { cancelable: true });
  window.dispatchEvent(event);
  return event.defaultPrevented;
}

describe("useLeaveGuard", () => {
  afterEach(() => vi.restoreAllMocks());

  it("asks before unsaved work is left", () => {
    const confirm = vi.spyOn(window, "confirm").mockReturnValue(false);
    render(<Page dirty />);
    expect(fireEvent.click(screen.getByText("leave"))).toBe(false);
    expect(confirm).toHaveBeenCalledWith(
      "Bạn có thay đổi chưa lưu. Rời trang này?",
    );
    expect(closeTab()).toBe(true);
  });

  it("is quiet when nothing is unsaved", () => {
    const confirm = vi.spyOn(window, "confirm");
    const { rerender } = render(<Page dirty />);
    rerender(<Page dirty={false} />);
    fireEvent.click(screen.getByText("leave"));
    expect(confirm).not.toHaveBeenCalled();
    expect(closeTab()).toBe(false);
  });
});
