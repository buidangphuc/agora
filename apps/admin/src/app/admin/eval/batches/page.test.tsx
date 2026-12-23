import { render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { createBatch } from "@/lib/gateway/eval";
import { getPrincipal, getToken } from "@/lib/gateway/session";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";

import BatchesPage from "./page";

vi.mock("next/navigation", () => ({
  redirect: vi.fn(),
  notFound: vi.fn(),
}));
vi.mock("next/cache", () => ({ revalidatePath: vi.fn() }));
vi.mock("@fe-platform/session/guest-guard", () => ({
  redirectGuestToLogin: vi.fn(),
}));
vi.mock("@/lib/gateway/session", () => ({
  getPrincipal: vi.fn(),
  getToken: vi.fn(),
}));
vi.mock("@/lib/gateway/eval", () => ({
  createBatch: vi.fn(),
}));
vi.mock("@/features/eval/batchActions", () => ({
  createBatchAction: vi.fn(),
}));

const admin = { id: "u-a", name: "Admin", scopes: ["admin"] };
const labeler = { id: "u-l", name: "Labeler", scopes: ["eval.label"] };
const buyer = { id: "u-b", name: "Buyer", scopes: ["order.read"] };
const FORBIDDEN_TITLE = "Cần tài khoản Quản trị";

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(getPrincipal).mockReturnValue(admin);
  vi.mocked(getToken).mockReturnValue("tok");
});

describe("BatchesPage", () => {
  it("refuses non-admin accounts (Eval admin UI: A labeler cannot reach batch creation)", async () => {
    for (const principal of [labeler, buyer]) {
      vi.mocked(getPrincipal).mockReturnValue(principal);
      const { unmount } = render(await BatchesPage());
      expect(screen.getByText(FORBIDDEN_TITLE)).toBeInTheDocument();
      expect(screen.queryByLabelText("Kích thước lô")).toBeNull();
      unmount();
    }
    expect(createBatch).not.toHaveBeenCalled();
  });

  it("redirects an anonymous visitor to login", async () => {
    vi.mocked(getPrincipal).mockReturnValue(null);
    await BatchesPage();
    expect(redirectGuestToLogin).toHaveBeenCalledWith("/admin/eval/batches");
    expect(createBatch).not.toHaveBeenCalled();
  });

  it("shows the batch form to an admin without calling the gateway", async () => {
    render(await BatchesPage());
    expect(screen.queryByText(FORBIDDEN_TITLE)).toBeNull();
    expect(
      screen.getByRole("heading", { name: "Tạo lô gán nhãn" }),
    ).toBeInTheDocument();
    expect(screen.getByLabelText("Kích thước lô")).toBeInTheDocument();
    expect(createBatch).not.toHaveBeenCalled();
  });
});
