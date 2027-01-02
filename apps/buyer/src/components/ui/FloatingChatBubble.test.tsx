import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { FloatingChatBubble } from "./FloatingChatBubble";

vi.mock("next/navigation", () => ({ usePathname: () => "/listing/l1" }));

describe("FloatingChatBubble", () => {
  it("links to the chat page", () => {
    render(<FloatingChatBubble />);
    expect(
      screen.getByRole("link", { name: "Mở hộp thư tin nhắn và hỗ trợ" }),
    ).toHaveAttribute("href", "/chat");
  });

  it("sits above whatever bottom bar the page has, by its measured height", () => {
    render(<FloatingChatBubble />);
    const wrapper = screen.getByRole("link", {
      name: "Mở hộp thư tin nhắn và hỗ trợ",
    }).parentElement;
    expect(wrapper?.className).toContain(
      "bottom-[calc(var(--bottom-bar-height,0px)+theme(spacing.5))]",
    );
    expect(wrapper?.className).toContain("z-floating");
    expect(wrapper?.className).not.toContain("body:has");
  });

  it("shows no pulse, because no presence data stands behind it", () => {
    const { container } = render(<FloatingChatBubble />);
    expect(container.querySelector(".animate-ping")).toBeNull();
  });
});
