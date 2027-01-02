import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { AssistantChatView } from "./AssistantChatView";

const noop = vi.fn();

function view(loading = false) {
  return render(
    <AssistantChatView
      messages={[
        {
          id: "m1",
          sender: "ai",
          text: "Chào bạn",
          suggested_followups: ["Rẻ hơn"],
          provenance: { requestId: "r1" } as never,
          time: "",
        },
      ]}
      input=""
      loading={loading}
      onInputChange={noop}
      onSend={noop}
      onProductOpen={noop}
      onBuy={noop}
      canVote
    />,
  );
}

describe("AssistantChatView", () => {
  it("reads at body size and gives each control 44 px", () => {
    view();
    expect(screen.getByRole("textbox")).toHaveClass("text-base", "min-h-touch");
    expect(screen.getByText("Chào bạn").parentElement).toHaveClass("text-base");
    for (const name of ["Hữu ích", "Không hữu ích"]) {
      expect(screen.getByRole("button", { name })).toHaveClass(
        "min-h-touch",
        "min-w-touch",
      );
    }
    expect(screen.getByRole("button", { name: "Rẻ hơn" })).toHaveClass(
      "min-h-touch",
    );
    expect(screen.getByRole("button", { name: /Gửi/ })).toHaveClass(
      "min-h-touch",
    );
  });

  it("speaks to a shopper, without developer words", () => {
    const { container } = view(true);
    expect(container.textContent).not.toMatch(/RAG|vector|catalog|COPILOT/i);
    expect(
      screen.getByText("Đang tìm sản phẩm phù hợp..."),
    ).toBeInTheDocument();
  });
});
