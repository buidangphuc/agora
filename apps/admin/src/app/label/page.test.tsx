import { cleanup, render, screen } from "@testing-library/react";
import { redirect } from "next/navigation";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { STAFF_PERMISSIONS } from "@/domain/staffPermissions";
import { nextTask } from "@/lib/gateway/eval";
import { getPrincipal, getToken } from "@/lib/gateway/session";
import { forbiddenMatches } from "@/test/forbiddenWords";

import LabelPage from "./page";

vi.mock("next/navigation", () => ({
  redirect: vi.fn(() => {
    throw new Error("NEXT_REDIRECT");
  }),
  notFound: vi.fn(),
  useRouter: () => ({ refresh: vi.fn(), push: vi.fn() }),
}));
vi.mock("next/cache", () => ({ revalidatePath: vi.fn() }));
vi.mock("@/lib/gateway/session", () => ({
  getPrincipal: vi.fn(),
  getToken: vi.fn(),
}));
vi.mock("@/lib/gateway/eval", () => ({
  nextTask: vi.fn(),
  submitLabel: vi.fn(),
}));
vi.mock("@/features/eval/labelActions", () => ({ submitLabelAction: vi.fn() }));
vi.mock("@/features/auth/actions", () => ({
  logoutAction: vi.fn(),
  loginAction: vi.fn(),
}));
vi.mock("next/headers", () => ({
  headers: vi.fn(async () => new Headers()),
  cookies: vi.fn(async () => ({ get: () => undefined })),
}));

const labeler = { id: "u-l", name: "Labeler", scopes: ["eval.label"] };
const admin = {
  id: "u-a",
  name: "Admin",
  scopes: STAFF_PERMISSIONS.map((p) => p.name),
};
const buyer = { id: "u-b", name: "Buyer", scopes: ["order.read"] };

const task = {
  taskId: "t-1",
  question: "Câu hỏi mẫu",
  answer: "Câu trả lời mẫu",
  context: "Ngữ cảnh mẫu",
  cards: [],
};

async function renderPage() {
  return render(await LabelPage());
}

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(getToken).mockReturnValue("tok");
  vi.mocked(getPrincipal).mockReturnValue(labeler);
  vi.mocked(nextTask).mockResolvedValue({
    status: "ok",
    task,
    remaining: 2,
  });
});
afterEach(cleanup);

describe("/label page", () => {
  it("shows retry on gateway failure (Labeling UI: A gateway failure shows a retry state)", async () => {
    vi.mocked(nextTask).mockResolvedValue({ status: "unavailable" });
    const { container } = await renderPage();
    expect(screen.getByRole("button", { name: /Thử lại/ })).toBeTruthy();
    expect(container.textContent).not.toContain(task.question);
    expect(screen.queryByRole("radio")).toBeNull();
    expect(forbiddenMatches(container.textContent ?? "")).toEqual([]);
  });

  it("shows a generic state on not found (Labeling UI: An unavailable task is shown as not found)", async () => {
    vi.mocked(nextTask).mockResolvedValue({ status: "not_found" });
    const { container } = await renderPage();
    expect(screen.getByText("Nhiệm vụ không còn khả dụng")).toBeTruthy();
    expect(screen.queryByRole("radio")).toBeNull();
    expect(container.textContent).not.toContain(task.question);
  });

  it("shows forbidden on permission denied (Labeling UI: A gateway denial on the task shows the forbidden view)", async () => {
    vi.mocked(nextTask).mockResolvedValue({ status: "forbidden" });
    const { container } = await renderPage();
    expect(screen.getByText("Không có quyền")).toBeTruthy();
    expect(container.textContent).not.toContain(task.question);
  });

  it("redirects an anonymous visitor to login (Labeling UI: An anonymous visitor is redirected to login)", async () => {
    vi.mocked(getPrincipal).mockReturnValue(null);
    await expect(LabelPage()).rejects.toThrow("NEXT_REDIRECT");
    expect(redirect).toHaveBeenCalledWith("/login?returnUrl=%2Flabel");
    expect(nextTask).not.toHaveBeenCalled();
  });

  it("refuses an account without eval.label (Labeling UI: A buyer account is refused on the labelling screen)", async () => {
    vi.mocked(getPrincipal).mockReturnValue(buyer);
    await renderPage();
    expect(screen.getByText("Không có quyền")).toBeTruthy();
    expect(nextTask).not.toHaveBeenCalled();
  });

  it("renders for an admin (Labeling UI: An admin can label too)", async () => {
    vi.mocked(getPrincipal).mockReturnValue(admin);
    await renderPage();
    expect(screen.getByText(task.question)).toBeTruthy();
    expect(screen.getByText(task.answer)).toBeTruthy();
    expect(nextTask).toHaveBeenCalledTimes(1);
  });

  it("renders the task for a labeler", async () => {
    await renderPage();
    expect(screen.getByText(task.question)).toBeTruthy();
    expect(screen.getByRole("radio", { name: "Đạt" })).toBeTruthy();
    expect(screen.getByRole("radio", { name: "Không đạt" })).toBeTruthy();
    expect(
      screen
        .queryAllByRole("link")
        .filter((a) => a.getAttribute("href")?.includes("/admin")),
    ).toEqual([]);
  });

  it("hides the queue length (Labeling UI: Forbidden words are absent from the labelling screen)", async () => {
    vi.mocked(nextTask).mockResolvedValue({
      status: "ok",
      task,
      remaining: 4271,
    });
    const { container } = await renderPage();
    expect(container.textContent ?? "").not.toContain("4271");
    expect(forbiddenMatches(container.textContent ?? "")).toEqual([]);
  });
});
