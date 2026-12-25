import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { trackAiInteraction } from "@/lib/analytics/ai";
import { MagicListingAssist } from "./MagicListingAssist";
import { magicListingAction } from "./actions";

vi.mock("./actions", () => ({ magicListingAction: vi.fn() }));
vi.mock("@/lib/analytics/ai", () => ({ trackAiInteraction: vi.fn() }));
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => ({ success: vi.fn(), error: vi.fn() }),
}));

const suggestion = {
  generatedTitle: "Phone Pro - Chính hãng",
  generatedDescription: "Mô tả AI",
  suggestedCategoryId: "cat1",
  suggestedPriceMin: 4000000,
  suggestedPriceMax: 5000000,
  highlightTags: ["Chính Hãng"],
  comparableCount: 6,
};

function events(action?: string) {
  return vi
    .mocked(trackAiInteraction)
    .mock.calls.map(([surface, a]) => ({ surface, action: a }))
    .filter((e) => action === undefined || e.action === action);
}

const generate = () =>
  fireEvent.click(screen.getByRole("button", { name: "Tạo gợi ý" }));

beforeEach(() => vi.clearAllMocks());

describe("MagicListingAssist ai_interaction", () => {
  // Scenario: A generated draft reports shown once
  it("reports shown once per draft", async () => {
    vi.mocked(magicListingAction).mockResolvedValue({
      ok: true,
      data: suggestion,
    });
    const onApply = vi.fn();
    const { rerender } = render(
      <MagicListingAssist title="Phone" categoryId="" onApply={onApply} />,
    );
    expect(events()).toEqual([]);

    generate();
    await screen.findByTestId("magic-suggestion");
    await waitFor(() => expect(events("shown")).toHaveLength(1));
    expect(events("shown")[0]).toEqual({
      surface: "magic_listing",
      action: "shown",
    });

    // Parent re-renders (typing elsewhere in the form) do not re-report.
    rerender(
      <MagicListingAssist title="Phone 2" categoryId="" onApply={onApply} />,
    );
    rerender(
      <MagicListingAssist title="Phone 23" categoryId="c" onApply={onApply} />,
    );
    expect(events("shown")).toHaveLength(1);
    expect(events("dismissed")).toEqual([]);
  });

  it("reports shown once per draft: a second generated draft reports a second shown", async () => {
    vi.mocked(magicListingAction).mockResolvedValue({
      ok: true,
      data: suggestion,
    });
    render(
      <MagicListingAssist title="Phone" categoryId="" onApply={vi.fn()} />,
    );
    generate();
    await screen.findByTestId("magic-suggestion");
    await waitFor(() => expect(events("shown")).toHaveLength(1));

    generate();
    await waitFor(() => expect(magicListingAction).toHaveBeenCalledTimes(2));
    await screen.findByTestId("magic-suggestion");
    await waitFor(() => expect(events("shown")).toHaveLength(2));
  });

  // Scenario: Applying reports accepted
  it("reports accepted on apply", async () => {
    vi.mocked(magicListingAction).mockResolvedValue({
      ok: true,
      data: suggestion,
    });
    const onApply = vi.fn();
    render(
      <MagicListingAssist title="Phone" categoryId="" onApply={onApply} />,
    );
    generate();
    await screen.findByTestId("magic-suggestion");
    expect(events("accepted")).toEqual([]);

    fireEvent.click(screen.getByRole("button", { name: "Áp dụng tất cả" }));
    expect(onApply).toHaveBeenCalledWith({
      title: "Phone Pro - Chính hãng",
      description: "Mô tả AI",
      price: 4000000,
    });
    expect(events("accepted")).toEqual([
      { surface: "magic_listing", action: "accepted" },
    ]);

    fireEvent.click(screen.getByRole("button", { name: "Áp dụng: Tiêu đề" }));
    expect(events("accepted")).toHaveLength(2);
  });

  // Scenario: A failed or empty generation reports nothing
  it("reports nothing on failed generation", async () => {
    vi.mocked(magicListingAction).mockResolvedValueOnce({
      ok: false,
      error: "AI tạm thời không phản hồi.",
    });
    render(
      <MagicListingAssist title="Phone" categoryId="" onApply={vi.fn()} />,
    );
    generate();
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "AI tạm thời không phản hồi.",
    );
    expect(events()).toEqual([]);

    vi.mocked(magicListingAction).mockResolvedValueOnce({
      ok: true,
      data: undefined,
    } as never);
    generate();
    await waitFor(() => expect(magicListingAction).toHaveBeenCalledTimes(2));
    expect(
      await screen.findByText("AI chưa có gợi ý cho sản phẩm này."),
    ).toBeInTheDocument();
    expect(screen.queryByTestId("magic-suggestion")).not.toBeInTheDocument();
    expect(events()).toEqual([]);
  });
});

describe("MagicListingAssist provenance", () => {
  const withProv = {
    ...suggestion,
    requestId: "req-1",
    modelVersion: "mock:v1",
  };
  const prov = { impressionId: "req-1", modelVersion: "mock:v1" };

  // Scenario: Shown beacon carries provenance
  it("shown beacon carries request id and model version", async () => {
    vi.mocked(magicListingAction).mockResolvedValue({
      ok: true,
      data: withProv,
    });
    render(
      <MagicListingAssist title="Phone" categoryId="" onApply={vi.fn()} />,
    );
    generate();
    await screen.findByTestId("magic-suggestion");
    await waitFor(() =>
      expect(trackAiInteraction).toHaveBeenCalledWith(
        "magic_listing",
        "shown",
        undefined,
        prov,
      ),
    );
  });

  // Scenario: Accepted beacon reuses the same provenance
  it("accepted beacon reuses the shown provenance", async () => {
    vi.mocked(magicListingAction).mockResolvedValue({
      ok: true,
      data: withProv,
    });
    render(
      <MagicListingAssist
        title="Phone"
        categoryId=""
        listingId="lst_9"
        onApply={vi.fn()}
      />,
    );
    generate();
    await screen.findByTestId("magic-suggestion");
    fireEvent.click(screen.getByRole("button", { name: "Áp dụng: Tiêu đề" }));
    expect(trackAiInteraction).toHaveBeenCalledWith(
      "magic_listing",
      "accepted",
      "lst_9",
      prov,
    );
  });

  // Scenario: Older ai returns no provenance
  it("empty provenance still shows the suggestion and sends no invented ids", async () => {
    vi.mocked(magicListingAction).mockResolvedValue({
      ok: true,
      data: { ...suggestion, requestId: "", modelVersion: "" },
    });
    render(
      <MagicListingAssist title="Phone" categoryId="" onApply={vi.fn()} />,
    );
    generate();
    await screen.findByTestId("magic-suggestion");
    await waitFor(() => expect(events("shown")).toHaveLength(1));
    for (const call of vi.mocked(trackAiInteraction).mock.calls) {
      const p = call[3] as Record<string, string> | undefined;
      expect(p?.impressionId || undefined).toBeUndefined();
      expect(p?.modelVersion || undefined).toBeUndefined();
    }
  });

  // Scenario: Tracker failure never breaks the action
  it("tracker failure does not break the assist", async () => {
    vi.mocked(magicListingAction).mockResolvedValue({
      ok: true,
      data: withProv,
    });
    vi.mocked(trackAiInteraction).mockImplementation(() => {
      throw new Error("tracker down");
    });
    const onApply = vi.fn();
    render(
      <MagicListingAssist title="Phone" categoryId="" onApply={onApply} />,
    );
    generate();
    expect(await screen.findByTestId("magic-suggestion")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Áp dụng: Tiêu đề" }));
    expect(onApply).toHaveBeenCalledWith({ title: "Phone Pro - Chính hãng" });
    vi.mocked(trackAiInteraction).mockReset();
  });

  // Scenario: AI failure sends no beacon
  it("failed suggestion sends no beacon", async () => {
    vi.mocked(magicListingAction).mockResolvedValue({
      ok: false,
      error: "AI tạm thời không phản hồi.",
    });
    render(
      <MagicListingAssist title="Phone" categoryId="" onApply={vi.fn()} />,
    );
    generate();
    expect(await screen.findByRole("alert")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Thử lại" })).toBeInTheDocument();
    expect(trackAiInteraction).not.toHaveBeenCalled();
  });

  // Scenario: Suggestion never overwrites the form on its own
  it("never overwrites the form on its own", async () => {
    vi.mocked(magicListingAction).mockResolvedValue({
      ok: true,
      data: withProv,
    });
    const onApply = vi.fn();
    render(
      <MagicListingAssist
        title="Điện thoại của tôi"
        categoryId=""
        onApply={onApply}
      />,
    );
    generate();
    await screen.findByTestId("magic-suggestion");
    await waitFor(() => expect(events("shown")).toHaveLength(1));
    expect(onApply).not.toHaveBeenCalled();
  });
});

describe("MagicListingAssist price", () => {
  async function show(data: Partial<typeof suggestion>, onApply = vi.fn()) {
    vi.mocked(magicListingAction).mockResolvedValue({
      ok: true,
      data: { ...suggestion, ...data },
    });
    render(
      <MagicListingAssist title="Phone" categoryId="" onApply={onApply} />,
    );
    generate();
    return screen.findByTestId("magic-suggestion");
  }

  it("names the similar products behind the price", async () => {
    const card = await show({});
    expect(card).toHaveTextContent("Dựa trên 6 sản phẩm tương tự");
    expect(screen.getByTestId("magic-price-range")).toHaveTextContent(
      /4\.000\.000.* - .*5\.000\.000/,
    );
    expect(card).not.toHaveTextContent("Chưa đủ sản phẩm tương tự");
  });

  it("says so when there are too few similar products", async () => {
    const onApply = vi.fn();
    const card = await show(
      { suggestedPriceMin: 0, suggestedPriceMax: 0, comparableCount: 3 },
      onApply,
    );
    expect(card).toHaveTextContent("Chưa đủ sản phẩm tương tự để gợi ý giá");
    expect(card).not.toHaveTextContent("Dựa trên");
    expect(screen.queryByTestId("magic-price-range")).not.toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: /Áp dụng giá/ }),
    ).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Áp dụng tất cả" }));
    expect(onApply).toHaveBeenCalledWith({
      title: suggestion.generatedTitle,
      description: suggestion.generatedDescription,
      price: undefined,
    });
  });
});
