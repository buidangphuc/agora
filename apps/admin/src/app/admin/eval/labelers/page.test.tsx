import { render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { createLabeler } from "@/lib/gateway/eval";
import { getPrincipal, getToken } from "@/lib/gateway/session";

import LabelersPage from "./page";

vi.mock("next/navigation", () => ({
  redirect: vi.fn(),
  notFound: vi.fn(),
}));
vi.mock("next/cache", () => ({ revalidatePath: vi.fn() }));
vi.mock("@/lib/gateway/session", () => ({
  getPrincipal: vi.fn(),
  getToken: vi.fn(),
}));
vi.mock("@/lib/gateway/eval", () => ({
  createLabeler: vi.fn(),
}));
vi.mock("@/features/eval/labelerActions", () => ({
  createLabelerAction: vi.fn(),
}));

const admin = { id: "u-a", name: "Admin", scopes: ["staff.manage"] };
const labeler = { id: "u-l", name: "Labeler", scopes: ["eval.label"] };
const buyer = { id: "u-b", name: "Buyer", scopes: ["order.read"] };
const member = { id: "u-m", name: "AI", scopes: ["eval.admin", "admin"] };
const FORBIDDEN_TITLE = "Không có quyền";

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(getPrincipal).mockReturnValue(admin);
  vi.mocked(getToken).mockReturnValue("tok");
});

describe("LabelersPage", () => {
  it("refuses non-admin accounts (Eval admin UI: A labeler cannot create labelers)", async () => {
    for (const principal of [labeler, buyer, member]) {
      vi.mocked(getPrincipal).mockReturnValue(principal);
      const { unmount } = render(await LabelersPage());
      expect(screen.getByText(FORBIDDEN_TITLE)).toBeInTheDocument();
      expect(screen.queryByRole("textbox")).toBeNull();
      unmount();
    }
    expect(createLabeler).not.toHaveBeenCalled();
  });

  it("shows a username form to an admin without calling the gateway (Eval admin UI: The one-time password is shown once)", async () => {
    render(await LabelersPage());
    expect(screen.queryByText(FORBIDDEN_TITLE)).toBeNull();
    expect(screen.getAllByRole("textbox")).toHaveLength(1);
    expect(createLabeler).not.toHaveBeenCalled();
  });
});
