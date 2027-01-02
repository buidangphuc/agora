import { useAsyncAction } from "@fe-platform/ui";
import { act, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { ToastProvider, toast, useToast } from "./ToastProvider";

function Trigger({ kind }: { kind: "error" | "success" | "info" | "warning" }) {
  const toaster = useToast();
  return (
    <button type="button" onClick={() => toaster[kind](`${kind} message`)}>
      fire
    </button>
  );
}

function statusesWith(text: string) {
  return screen
    .queryAllByRole("status")
    .filter((el) => el.textContent?.includes(text));
}

describe("ToastProvider roles", () => {
  it("announces an error toast as an alert", async () => {
    render(
      <ToastProvider>
        <Trigger kind="error" />
      </ToastProvider>,
    );
    act(() => screen.getByText("fire").click());
    expect(await screen.findByRole("alert")).toHaveTextContent("error message");
  });

  it("announces success and info toasts as one status, not alert", async () => {
    render(
      <ToastProvider>
        <Trigger kind="success" />
      </ToastProvider>,
    );
    act(() => screen.getByText("fire").click());
    await screen.findByText("success message");
    expect(statusesWith("success message")).toHaveLength(1);
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("shows a warning toast in the warning tone", async () => {
    render(
      <ToastProvider>
        <Trigger kind="warning" />
      </ToastProvider>,
    );
    act(() => screen.getByText("fire").click());
    const title = await screen.findByText("warning message");
    expect(title.closest("[data-tone]")).toHaveAttribute(
      "data-tone",
      "warning",
    );
  });

  it("shows toasts sent through the global helper", async () => {
    render(
      <ToastProvider>
        <p>app</p>
      </ToastProvider>,
    );
    act(() => toast.error("from outside"));
    expect(await screen.findByRole("alert")).toHaveTextContent("from outside");
  });

  it("closes a toast from its dismiss button", async () => {
    render(
      <ToastProvider>
        <Trigger kind="info" />
      </ToastProvider>,
    );
    act(() => screen.getByText("fire").click());
    await screen.findByText("info message");
    act(() => screen.getByRole("button", { name: "Đóng" }).click());
    expect(screen.queryByText("info message")).toBeNull();
  });
});

function Saver({ error }: { error: Error }) {
  const { run } = useAsyncAction();
  return (
    <button
      type="button"
      onClick={() =>
        run(async () => {
          throw error;
        })
      }
    >
      save
    </button>
  );
}

describe("ToastProvider and thrown actions", () => {
  afterEach(() => vi.restoreAllMocks());

  it("shows a generic error toast when an action throws", async () => {
    vi.spyOn(console, "error").mockImplementation(() => {});
    render(
      <ToastProvider>
        <Saver error={new Error("secret backend detail")} />
      </ToastProvider>,
    );
    await act(async () => screen.getByText("save").click());
    const alert = screen.getByRole("alert");
    expect(alert).toHaveTextContent("Đã có lỗi xảy ra. Vui lòng thử lại.");
    expect(alert).not.toHaveTextContent("secret");
  });

  it("stays quiet when an action redirects", async () => {
    render(
      <ToastProvider>
        <Saver
          error={Object.assign(new Error("NEXT_REDIRECT"), {
            digest: "NEXT_REDIRECT;push;/login;307;",
          })}
        />
      </ToastProvider>,
    );
    await act(async () => screen.getByText("save").click());
    expect(screen.queryByRole("alert")).toBeNull();
  });
});

describe("ToastProvider time", () => {
  afterEach(() => vi.useRealTimers());

  const wait = (ms: number) => act(() => vi.advanceTimersByTime(ms));

  it("stays at least 5 s and stops on hover and focus", () => {
    vi.useFakeTimers();
    render(
      <ToastProvider>
        <p>app</p>
      </ToastProvider>,
    );
    act(() => toast.success("saved", 1000));
    wait(4900);
    expect(screen.getByText("saved")).toBeInTheDocument();
    const list = screen.getByRole("list");
    fireEvent.pointerMove(list);
    wait(60000);
    expect(screen.getByText("saved")).toBeInTheDocument();
    fireEvent.pointerLeave(list);
    fireEvent.focusIn(list);
    wait(60000);
    expect(screen.getByText("saved")).toBeInTheDocument();
    fireEvent.focusOut(list);
    wait(200);
    expect(screen.queryByText("saved")).toBeNull();
  });
});
