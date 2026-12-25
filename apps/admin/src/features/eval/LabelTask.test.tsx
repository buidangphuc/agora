import { violations } from "@fe-platform/ui/testing/axe";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type { BlindTaskView } from "@/lib/gateway/eval";
import { forbiddenMatches, visibleText } from "@/test/forbiddenWords";

import { LabelTask } from "./LabelTask";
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

describe("LabelTask", () => {
  it("renders only the blind fields (Labeling UI: A task shows the blind content only)", () => {
    const { container } = render(<LabelTask task={task} remaining={3} />);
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
    const withTask = render(<LabelTask task={task} remaining={3} />);
    expect(forbiddenMatches(visibleText(withTask.container))).toEqual([]);
    cleanup();
    const counted = render(<LabelTask task={task} remaining={4271} />);
    expect(counted.container.textContent ?? "").not.toContain("4271");
    expect(counted.container.innerHTML).not.toContain("4271");
    cleanup();
    const done = render(<LabelTask task={null} remaining={0} />);
    expect(done.container.textContent ?? "").not.toBe("");
    expect(forbiddenMatches(visibleText(done.container))).toEqual([]);
  });

  it("renders task text as plain text (Labeling UI: Task text is never interpreted as HTML)", () => {
    const evil = "<img src=x onerror=alert(1)>";
    const { container } = render(
      <LabelTask task={{ ...task, answer: evil }} remaining={1} />,
    );
    expect(container.textContent).toContain(evil);
    expect(container.querySelectorAll("img[src='x']")).toHaveLength(0);
    expect(container.querySelectorAll("[onerror]")).toHaveLength(0);
  });

  it("shows the done state for an empty queue (Labeling UI: An empty queue shows the done state)", () => {
    render(<LabelTask task={null} remaining={0} />);
    expect(screen.getByText("Hết việc cần gán nhãn")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Gửi nhãn" })).toBeNull();
    expect(screen.queryByRole("radio")).toBeNull();
    expect(screen.queryByRole("textbox")).toBeNull();
  });

  it("disables submit without a verdict (Labeling UI: No verdict means no submit)", () => {
    render(<LabelTask task={task} remaining={2} />);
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
    render(<LabelTask task={task} remaining={2} />);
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

  it("never shows the remaining count (Labeling UI: A task shows the blind content only)", () => {
    const { container } = render(<LabelTask task={task} remaining={4271} />);
    expect(container.textContent ?? "").not.toMatch(/4271/);
    expect(container.textContent ?? "").not.toMatch(
      /c\u00f2n l\u1ea1i|remaining|queue|h\u00e0ng \u0111\u1ee3i/i,
    );
  });

  it("replaces a task that is gone with the next one (Labeling UI: A task that is no longer available is replaced)", async () => {
    vi.mocked(submitLabelAction).mockResolvedValue({
      ok: false,
      code: "task_gone",
      error: "Nhiệm vụ đã đóng",
    });
    const next: BlindTaskView = {
      taskId: "task-next",
      question: "Câu hỏi tiếp theo?",
      answer: "Trả lời tiếp theo.",
      context: "Ngữ cảnh tiếp theo.",
      cards: [],
    };
    const { rerender } = render(<LabelTask task={task} remaining={2} />);
    fireEvent.click(screen.getByRole("radio", { name: "Đạt" }));
    fireEvent.click(submitButton());
    await waitFor(() =>
      expect(screen.getByText("Nhiệm vụ đã đóng")).toBeTruthy(),
    );
    expect(refresh).toHaveBeenCalledTimes(1);
    rerender(<LabelTask task={next} remaining={1} />);
    await waitFor(() => expect(screen.getByText(next.question)).toBeTruthy());
    expect(screen.queryByText(task.question)).toBeNull();
    expect(screen.queryByText(task.answer)).toBeNull();
    expect((submitButton() as HTMLButtonElement).disabled).toBe(true);
    fireEvent.click(screen.getByRole("radio", { name: "Đạt" }));
    fireEvent.click(submitButton());
    expect(vi.mocked(submitLabelAction).mock.calls.at(-1)?.[0]).toMatchObject({
      taskId: "task-next",
    });
  });

  it("shows the next task returned by a successful submit (Labeling UI: A task that is no longer available is replaced)", async () => {
    const next: BlindTaskView = {
      taskId: "task-next",
      question: "Câu hỏi kế?",
      answer: "Đáp án kế.",
      context: "Ngữ cảnh kế.",
      cards: [],
    };
    vi.mocked(submitLabelAction).mockResolvedValue({
      ok: true,
      data: { task: next, remaining: 1 },
    });
    render(<LabelTask task={task} remaining={2} />);
    fireEvent.click(screen.getByRole("radio", { name: "Đạt" }));
    fireEvent.click(submitButton());
    await waitFor(() => expect(screen.getByText(next.question)).toBeTruthy());
    expect(screen.queryByText(task.question)).toBeNull();
  });
});

describe("LabelTask accessibility", () => {
  it("a task before and after a refused submit has no axe violations", async () => {
    render(<LabelTask task={task} remaining={3} />);
    expect(await violations(document.body)).toEqual([]);
    fireEvent.click(submitButton());
    expect(await violations(document.body)).toEqual([]);
  });
});
