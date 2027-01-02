import { render, screen, waitFor } from "@testing-library/react";
import { beforeEach, expect, it, vi } from "vitest";

import { setupUser } from "@/test/user";
import { AddToCollectionButton } from "./AddToCollectionButton";
import { addToCollectionAction } from "./actions";

const toast = vi.hoisted(() => ({
  success: vi.fn(),
  error: vi.fn(),
  info: vi.fn(),
}));
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => toast,
}));
vi.mock("./actions", () => ({
  addToCollectionAction: vi.fn(),
  createCollectionAction: vi.fn(),
}));

const collections = [
  { id: "c1", name: "Mua sau", itemCount: 5, createdAt: "" },
  { id: "c2", name: "Quà tặng", itemCount: 0, createdAt: "" },
];

beforeEach(() => vi.clearAllMocks());

async function choose(name: RegExp) {
  const user = setupUser();
  render(
    <AddToCollectionButton
      listingId="l1"
      initialCollections={collections}
      loggedIn
    />,
  );
  await user.click(screen.getByTestId("add-to-collection"));
  await user.click(screen.getByRole("button", { name }));
}

it("adds the listing to the chosen collection and closes", async () => {
  vi.mocked(addToCollectionAction).mockResolvedValue({ ok: true });
  await choose(/Quà tặng/);
  expect(vi.mocked(addToCollectionAction).mock.calls).toEqual([["c2", "l1"]]);
  await waitFor(() => expect(screen.queryByText("Chọn bộ sưu tập")).toBeNull());
  expect(toast.success).toHaveBeenCalledWith('✓ Đã thêm vào "Quà tặng"');
});

it("keeps the popover open when the add fails", async () => {
  vi.mocked(addToCollectionAction).mockResolvedValue({
    ok: false,
    message: "Có lỗi xảy ra.",
  });
  await choose(/Mua sau/);
  expect(vi.mocked(addToCollectionAction).mock.calls).toEqual([["c1", "l1"]]);
  await waitFor(() =>
    expect(screen.getByText("Có lỗi xảy ra.")).toBeInTheDocument(),
  );
  expect(screen.getByText("Chọn bộ sưu tập")).toBeInTheDocument();
});
