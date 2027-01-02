import { act, fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { ReadFailure } from "./ReadFailure";

const refresh = vi.fn();
vi.mock("next/navigation", () => ({ useRouter: () => ({ refresh }) }));

describe("ReadFailure", () => {
  it("shows what failed and reads again on Thử lại", () => {
    render(<ReadFailure title="Không tải được đơn hàng" message="Thử sau." />);
    const alert = screen.getByRole("alert");
    expect(alert).toHaveTextContent("Không tải được đơn hàng");
    expect(alert).toHaveTextContent("Thử sau.");
    fireEvent.click(screen.getByRole("button", { name: "Thử lại" }));
    expect(refresh).toHaveBeenCalledTimes(1);
  });

  it("keeps Thử lại busy while the page is read again", async () => {
    let done = () => {};
    refresh.mockReturnValueOnce(
      new Promise<void>((resolve) => {
        done = resolve;
      }),
    );
    render(<ReadFailure message="Thử sau." />);
    const button = screen.getByRole("button", { name: "Thử lại" });
    fireEvent.click(button);
    expect(button).toBeDisabled();
    expect(button).toHaveAttribute("aria-busy", "true");
    await act(async () => done());
    expect(button).toBeEnabled();
  });
});
