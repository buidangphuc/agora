import { createEvent, fireEvent, render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { setupUser } from "@/test/user";

import { NotificationRowLink } from "./NotificationRowLink";
import { markNotificationReadAction } from "./actions";

const push = vi.hoisted(() => vi.fn());
vi.mock("next/navigation", () => ({
  unstable_rethrow: () => {},
  useRouter: () => ({ push }),
}));
vi.mock("./actions", () => ({ markNotificationReadAction: vi.fn() }));

const SELLER_URL = "http://localhost:3001/seller/orders/o1";

let view: ReturnType<typeof render>;

function renderRow(props: { href?: string; isRead?: boolean } = {}) {
  view = render(
    <NotificationRowLink
      id="n1"
      href={props.href ?? "/listing/l1"}
      isRead={props.isRead ?? false}
      type="order"
      className="row"
    >
      Thông báo 1
    </NotificationRowLink>,
  );
  return screen.getByTestId("notification-item");
}

function dispatch(row: HTMLElement, event: Event) {
  const stop = (e: Event) => {
    prevented = e.defaultPrevented;
    e.preventDefault();
  };
  let prevented = false;
  document.addEventListener(event.type, stop, { once: true });
  fireEvent(row, event);
  document.removeEventListener(event.type, stop);
  return prevented;
}

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(markNotificationReadAction).mockResolvedValue({ ok: true });
});

describe("NotificationRowLink", () => {
  it("a click on an unread row marks it as read once, then opens its link", async () => {
    let resolve!: (v: { ok: true }) => void;
    vi.mocked(markNotificationReadAction).mockReturnValue(
      new Promise((r) => {
        resolve = r;
      }),
    );
    const user = setupUser();
    const row = renderRow();
    await user.click(row);
    await user.click(row);
    expect(markNotificationReadAction).toHaveBeenCalledTimes(1);
    expect(markNotificationReadAction).toHaveBeenCalledWith("n1");
    expect(push).not.toHaveBeenCalled();

    resolve({ ok: true });
    await vi.waitFor(() => expect(push).toHaveBeenCalledWith("/listing/l1"));
    expect(push).toHaveBeenCalledTimes(1);
  });

  it.each([
    ["is refused", () => Promise.resolve({ ok: false as const, error: "x" })],
    ["throws", () => Promise.reject(new Error("offline"))],
  ])("still opens the link when the action %s", async (_name, result) => {
    vi.mocked(markNotificationReadAction).mockImplementation(result);
    await setupUser().click(renderRow());
    await vi.waitFor(() => expect(push).toHaveBeenCalledWith("/listing/l1"));
  });

  it("does not open the link when the buyer left the page before the action ended", async () => {
    let resolve!: (v: { ok: true }) => void;
    const pending = new Promise<{ ok: true }>((r) => {
      resolve = r;
    });
    vi.mocked(markNotificationReadAction).mockReturnValue(pending);
    await setupUser().click(renderRow());
    expect(markNotificationReadAction).toHaveBeenCalledTimes(1);
    view.unmount();

    resolve({ ok: true });
    await pending;
    await new Promise((r) => setTimeout(r, 0));
    expect(push).not.toHaveBeenCalled();
  });

  it("opens a seller-app link after marking the row as read", async () => {
    const row = renderRow({ href: SELLER_URL });
    expect(row).toHaveAttribute("href", SELLER_URL);
    await setupUser().click(row);
    expect(markNotificationReadAction).toHaveBeenCalledWith("n1");
    await vi.waitFor(() => expect(push).toHaveBeenCalledWith(SELLER_URL));
  });

  it("a row without a link only marks as read", async () => {
    await setupUser().click(renderRow({ href: "#" }));
    expect(markNotificationReadAction).toHaveBeenCalledWith("n1");
    expect(push).not.toHaveBeenCalled();
  });

  it("a read row makes no call and keeps the link behaviour", () => {
    const row = renderRow({ isRead: true });
    dispatch(row, createEvent.click(row));
    expect(markNotificationReadAction).not.toHaveBeenCalled();
    expect(push).not.toHaveBeenCalled();
  });

  it.each([
    ["meta", { metaKey: true }],
    ["ctrl", { ctrlKey: true }],
    ["shift", { shiftKey: true }],
    ["alt", { altKey: true }],
  ])(
    "a %s click marks as read and leaves the navigation to the browser",
    (_name, init) => {
      const row = renderRow();
      expect(dispatch(row, createEvent.click(row, init))).toBe(false);
      expect(markNotificationReadAction).toHaveBeenCalledWith("n1");
      expect(push).not.toHaveBeenCalled();
    },
  );

  it("a middle click marks as read, a right click does not", () => {
    const row = renderRow();
    const aux = (button: number) =>
      new MouseEvent("auxclick", { bubbles: true, cancelable: true, button });
    dispatch(row, aux(2));
    expect(markNotificationReadAction).not.toHaveBeenCalled();
    expect(dispatch(row, aux(1))).toBe(false);
    expect(markNotificationReadAction).toHaveBeenCalledTimes(1);
    expect(push).not.toHaveBeenCalled();
  });
});
