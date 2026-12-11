import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type { BlindTaskView } from "@/lib/gateway/eval";
import { forbiddenMatches } from "@/test/forbiddenWords";

import { LabelTaskView } from "./LabelTaskView";
import { submitLabelAction } from "./labelActions";

const refresh = vi.fn();

vi.mock("next/navigation", () => ({
  useRouter: () => ({ refresh, push: vi.fn() }),
  redirect: vi.fn(),
  notFound: vi.fn(),
}));
vi.mock("./labelActions", () => ({ submitLabelAction: vi.fn() }));

const TASK_ID = "task-9f3a-secret-id";

const task: BlindTaskView = {
  taskId: TASK_ID,
  question: "Áo thun này còn size M không?",
  answer: "Dạ còn size M ạ.",
  context: "Ngữ cảnh: người mua đang xem trang sản phẩm.",
  cards: [
    {
      title: "Áo thun cotton",
      price: 199000,
      currency: "VND",
      imageUrl: "https://img.example/a.jpg",
    },
    {
      title: "Armchair gỗ sồi",
      price: 2500000,
      currency: "VND",
      imageUrl: "https://img.example/b.jpg",
    },
  ],
};

beforeEach(() => vi.clearAllMocks());
afterEach(cleanup);

const submitButton = () => screen.getByRole("button", { name: "Gửi nhãn" });

describe("LabelTaskView", () => {
  it("renders only the blind fields (Labeling UI: A task shows the blind content only)", () => {
    const { container } = render(<LabelTaskView task={task} remaining={3} />);
    const text = container.textContent ?? "";
    expect(text).toContain(task.question);
    expect(text).toContain(task.answer);
    expect(text).toContain(task.context);
    expect(text).toContain("Áo thun cotton");
    expect(text).toContain("Armchair gỗ sồi");
    expect(text).not.toContain(TASK_ID);
    for (const a of Array.from(container.querySelectorAll("a"))) {
      expect(a.getAttribute("href") ?? "").not.toContain(TASK_ID);
    }
    expect(container.innerHTML).not.toContain(TASK_ID);
    const cardLinks = Array.from(container.querySelectorAll("a")).filter((a) =>
      /Áo thun cotton|Armchair/.test(a.textContent ?? ""),
    );
    expect(cardLinks).toHaveLength(0);
  });

  it("has no forbidden words in visible text (Labeling UI: Forbidden words are absent from the labelling screen)", () => {
    const withTask = render(<LabelTaskView task={task} remaining={3} />);
    expect(forbiddenMatches(withTask.container.textContent ?? "")).toEqual([]);
    cleanup();
    const done = render(<LabelTaskView task={null} remaining={0} />);
    expect(done.container.textContent ?? "").not.toBe("");
    expect(forbiddenMatches(done.container.textContent ?? "")).toEqual([]);
  });

  it("renders task text as plain text (Labeling UI: Task text is never interpreted as HTML)", () => {
    const evil = "<img src=x onerror=alert(1)>";
    const { container } = render(
      <LabelTaskView task={{ ...task, answer: evil }} remaining={1} />,
    );
    expect(container.textContent).toContain(evil);
    expect(container.querySelectorAll("img[src='x']")).toHaveLength(0);
    expect(container.querySelectorAll("[onerror]")).toHaveLength(0);
  });

  it("shows the done state for an empty queue (Labeling UI: An empty queue shows the done state)", () => {
    render(<LabelTaskView task={null} remaining={0} />);
    expect(screen.getByText("Hết việc cần gán nhãn")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Gửi nhãn" })).toBeNull();
    expect(screen.queryByRole("radio")).toBeNull();
    expect(screen.queryByRole("textbox")).toBeNull();
  });

  it("disables submit without a verdict (Labeling UI: No verdict means no submit)", () => {
    render(<LabelTaskView task={task} remaining={2} />);
    const btn = submitButton() as HTMLButtonElement;
    expect(btn.disabled).toBe(true);
    fireEvent.click(btn);
    expect(submitLabelAction).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole("radio", { name: "Đạt" }));
    expect((submitButton() as HTMLButtonElement).disabled).toBe(false);
  });

  it("submits once on double click (Labeling UI: Double click submits once)", async () => {
    let release: (v: unknown) => void = () => {};
    vi.mocked(submitLabelAction).mockReturnValue(
      new Promise((r) => {
        release = r;
      }) as never,
    );
    render(<LabelTaskView task={task} remaining={2} />);
    fireEvent.click(screen.getByRole("radio", { name: "Đạt" }));
    const btn = submitButton();
    fireEvent.click(btn);
    fireEvent.click(btn);
    expect(submitLabelAction).toHaveBeenCalledTimes(1);
    expect(vi.mocked(submitLabelAction).mock.calls[0][0]).toMatchObject({
      taskId: TASK_ID,
      verdict: "pass",
    });
    release({ ok: true, data: { task: null, remaining: 0 } });
    await waitFor(() =>
      expect(screen.getByText("Hết việc cần gán nhãn")).toBeTruthy(),
    );
    expect(submitLabelAction).toHaveBeenCalledTimes(1);
  });
});
