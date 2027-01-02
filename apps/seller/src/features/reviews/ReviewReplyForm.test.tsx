import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { ReviewReplyForm } from "./ReviewReplyForm";
import { replyToReviewAction } from "./actions";

vi.mock("./actions", () => ({ replyToReviewAction: vi.fn() }));
const toast = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn() }));
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => toast,
}));

beforeEach(() => vi.clearAllMocks());
afterEach(cleanup);

const field = () => screen.getByLabelText("Phản hồi của shop");
const send = () => screen.getByRole("button", { name: "Gửi phản hồi" });

function type(text: string) {
  render(<ReviewReplyForm listingId="l-1" reviewId="r1" />);
  fireEvent.change(field(), { target: { value: text } });
}

describe("ReviewReplyForm", () => {
  it("says that a reply is final", () => {
    type("");
    expect(
      screen.getByText("Sau khi gửi, bạn không thể sửa phản hồi."),
    ).toBeInTheDocument();
    expect(screen.getByText("0/500")).toBeInTheDocument();
    fireEvent.change(field(), { target: { value: "a".repeat(501) } });
    expect(field()).toHaveValue("a".repeat(500));
  });

  it("sends one trimmed reply", async () => {
    let finish: (v: { ok: true }) => void = () => {};
    vi.mocked(replyToReviewAction).mockReturnValue(
      new Promise((resolve) => {
        finish = resolve;
      }),
    );
    type("  Cảm ơn bạn  ");
    fireEvent.click(send());
    fireEvent.click(send());
    await waitFor(() => expect(field()).toBeDisabled());
    finish({ ok: true });
    await waitFor(() =>
      expect(toast.success).toHaveBeenCalledWith("Đã gửi phản hồi."),
    );
    expect(replyToReviewAction).toHaveBeenCalledTimes(1);
    expect(replyToReviewAction).toHaveBeenCalledWith("l-1", "r1", "Cảm ơn bạn");
  });

  it("sends nothing for an empty reply", () => {
    type("   ");
    expect(send()).toBeDisabled();
    fireEvent.click(send());
    expect(replyToReviewAction).not.toHaveBeenCalled();
  });

  it("keeps the text when the reply is refused", async () => {
    vi.mocked(replyToReviewAction).mockResolvedValue({
      ok: false,
      error: "Không gửi được",
    });
    type("Gọi 0912345678");
    fireEvent.click(send());
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Không gửi được",
    );
    expect(field()).toHaveValue("Gọi 0912345678");
  });
});
