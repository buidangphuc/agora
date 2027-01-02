import { act, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";

import {
  beaconsOf,
  beginBeaconCapture,
  drain,
  endBeaconCapture,
} from "@/test/listBeacons";
import { AssistantChat } from "./AssistantChat";
import { askAssistantAction } from "./actions";

vi.mock("./actions", () => ({
  askAssistantAction: vi.fn(),
  recordAssistantFeedbackAction: vi.fn(),
  buyNowFromAssistantAction: vi.fn(),
}));
vi.mock("next/navigation", () => ({
  useRouter: () => ({ push: vi.fn() }),
  usePathname: () => "/assistant",
  useSearchParams: () => new URLSearchParams(),
}));

let fetchMock: ReturnType<typeof vi.fn>;
beforeEach(() => {
  fetchMock = beginBeaconCapture();
});
afterEach(endBeaconCapture);

it("no beacon carries the prompt or the reply", async () => {
  vi.mocked(askAssistantAction).mockResolvedValue({
    ok: true,
    message: "",
    reply: {
      replyText: "SECRET-REPLY-8",
      productCards: [
        {
          listingId: "lst_1",
          title: "Tai nghe A",
          price: 1000,
          currency: "VND",
          imageUrl: "",
          discountRate: 0,
          ratingText: "",
        },
      ],
      suggestedFollowups: [],
      requestId: "req-1",
      modelVersion: "m1",
    },
  });
  render(<AssistantChat />);
  fireEvent.change(screen.getByPlaceholderText(/Nhập câu hỏi/), {
    target: { value: "SECRET-PROMPT-7" },
  });
  await act(async () => {
    fireEvent.click(screen.getByRole("button", { name: /Gửi/ }));
  });
  expect(askAssistantAction).toHaveBeenCalledWith(
    "SECRET-PROMPT-7",
    expect.any(Array),
  );
  expect(screen.getByText("SECRET-REPLY-8")).toBeInTheDocument();
  const open = screen.getByRole("link", { name: "Xem Ngay" });
  open.addEventListener("click", (e) => e.preventDefault());
  fireEvent.click(open);
  await drain();

  const beacons = beaconsOf(fetchMock);
  expect(
    beacons.flatMap((b) => (b.type === "ai_interaction" ? [b.properties] : [])),
  ).toEqual([
    { surface: "assistant", action: "shown" },
    { surface: "assistant", action: "accepted" },
  ]);
  expect(beacons.map((b) => b.type)).toContain("impression");
  expect(beacons.filter((b) => b.type === "click")).toMatchObject([
    {
      listingId: "lst_1",
      position: 1,
      placementId: "assistant.suggestions",
      impressionId: "req-1",
      modelVersion: "m1",
    },
  ]);
  const wire = JSON.stringify(beacons);
  expect(wire).not.toContain("SECRET-PROMPT-7");
  expect(wire).not.toContain("SECRET-REPLY-8");
  const layer = JSON.stringify(
    (window as unknown as { dataLayer: unknown[] }).dataLayer,
  );
  expect(layer).toContain("ai_interaction");
  expect(layer).not.toContain("SECRET-PROMPT-7");
  expect(layer).not.toContain("SECRET-REPLY-8");
});
