import { UserStatusReason } from "@fe-platform/contract/platform/identity/v1/identity_pb";
import { violations } from "@fe-platform/ui/testing/axe";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("next/navigation", () => ({
  useRouter: () => ({ refresh: vi.fn() }),
}));
const confirmStatus = () =>
  fireEvent.click(
    within(screen.getByRole("dialog")).getByRole("button", {
      name: "Xác nhận",
    }),
  );
const submitStatus = () => {
  fireEvent.submit(screen.getByTestId("users-status-form"));
  confirmStatus();
};
// The row form posts to the server action; keep the server-only gateway out.
vi.mock("./userActions", () => ({
  setUserStatusAction: vi.fn(async () => ({ ok: true, message: "" })),
}));

import type { AdminUserView } from "@/lib/gateway/users";

import { Users } from "./Users";
import { setUserStatusAction } from "./userActions";

// Contract under test (implementer creates src/features/admin/UsersView.tsx):
//   <Users users nextCursor filters selfId error? />
//   users: AdminUserView[] (id, displayName, loginHint, roles, status, statusReason,
//          statusUntil ISO "" if none)
//   nextCursor: string ("" = last page)
//   filters: { query: string; status: UserStatus | undefined; cursor: string }
//   selfId: signed-in admin's user id (no action form on that row)
//   error?: "unavailable"
// data-testids: users-search (GET form), users-row (each body row),
//   users-status-form (per-row form), users-flash (result message region).

afterEach(cleanup);

const user = (over: Partial<AdminUserView> = {}): AdminUserView => ({
  id: "u-1",
  displayName: "An",
  loginHint: "••••••678",
  roles: ["seller", "buyer"],
  status: "suspended",
  statusReason: UserStatusReason.FRAUD,
  statusUntil: "2026-10-20T10:00:00Z",
  ...over,
});

const base = {
  users: [user()],
  nextCursor: "",
  filters: { query: "", status: undefined, cursor: "" },
  selfId: "admin-1",
  canSetStatus: true,
  canLinkStaff: true,
};

describe("UsersView", () => {
  it("draws the actions only with user.set_status", () => {
    render(<Users {...base} canSetStatus={false} />);
    expect(screen.getAllByTestId("users-row")).toHaveLength(1);
    expect(screen.queryByTestId("users-status-form")).toBeNull();
  });

  it("renders one row with status and local until (Users UI: Rows show the user columns)", () => {
    render(<Users {...base} />);
    for (const h of [
      "Tên hiển thị",
      "Đăng nhập",
      "ID",
      "Vai trò",
      "Trạng thái",
      "Lý do",
      "Hết hạn lúc",
      "Thao tác",
    ]) {
      expect(screen.getByRole("columnheader", { name: h })).toBeInTheDocument();
    }
    expect(screen.getAllByRole("columnheader")).toHaveLength(8);
    const rows = screen.getAllByTestId("users-row");
    expect(rows).toHaveLength(1);
    const text = rows[0].textContent ?? "";
    expect(text).toContain("An••••••678u-1");
    expect(text).toContain("u-1");
    expect(text).toContain("seller, buyer");
    expect(text).toContain("Tạm khóa");
    expect(text).toContain("Gian lận");
    expect(text).not.toContain("fraud");
    expect(text).toContain("2026-10-20 17:00");
  });

  it("pre-fills the search form and exposes users-search (Users UI: Next page link carries cursor and filters)", () => {
    render(
      <Users
        {...base}
        filters={{ query: "an01", status: "banned", cursor: "" }}
      />,
    );
    const form = screen.getByTestId("users-search");
    expect(form.getAttribute("method")?.toLowerCase()).toBe("get");
    expect(form.getAttribute("action")).toBe("/admin/users");
    expect(
      within(form).getByLabelText("Số điện thoại, email, tên hiển thị hoặc ID"),
    ).toHaveValue("an01");
    expect(within(form).getByLabelText("Trạng thái")).toHaveValue("banned");
    expect(
      within(form).getByRole("button", { name: "Tìm" }),
    ).toBeInTheDocument();
  });

  it("next link keeps filters (Users UI: Next page link carries cursor and filters)", () => {
    render(
      <Users
        {...base}
        nextCursor="c3"
        filters={{ query: "an", status: undefined, cursor: "c2" }}
      />,
    );
    const link = screen.getByRole("link", { name: "Trang sau" });
    const href = link.getAttribute("href") ?? "";
    expect(href.startsWith("/admin/users?")).toBe(true);
    const q = new URL(href, "http://x").searchParams;
    expect(q.get("cursor")).toBe("c3");
    expect(q.get("query")).toBe("an");
  });

  it("next link keeps the status filter (Users UI: Next page link carries cursor and filters)", () => {
    render(
      <Users
        {...base}
        nextCursor="c3"
        filters={{ query: "", status: "suspended", cursor: "" }}
      />,
    );
    const href =
      screen.getByRole("link", { name: "Trang sau" }).getAttribute("href") ??
      "";
    const q = new URL(href, "http://x").searchParams;
    expect(q.get("status")).toBe("suspended");
    expect(q.get("cursor")).toBe("c3");
  });

  it("no next link on the last page (Users UI: Last page has no next link)", () => {
    render(<Users {...base} nextCursor="" />);
    expect(screen.queryByRole("link", { name: "Trang sau" })).toBeNull();
  });

  it("renders markup as text (Users UI: Markup in a username is shown as text)", () => {
    const evil = "<img src=x onerror=alert(1)>";
    const { container } = render(
      <Users {...base} users={[user({ displayName: evil })]} />,
    );
    expect(screen.getAllByTestId("users-row")[0].textContent).toContain(evil);
    expect(container.querySelectorAll("img")).toHaveLength(0);
  });

  it("shows the empty state (Users UI: No matching user)", () => {
    render(<Users {...base} users={[]} />);
    expect(screen.getByText("Không tìm thấy người dùng nào")).toBeVisible();
    expect(screen.queryAllByTestId("users-row")).toHaveLength(0);
  });

  it("shows the list error and keeps the search form (Users UI: No matching user)", () => {
    render(<Users {...base} users={[]} error="unavailable" />);
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Không tải được danh sách người dùng. Vui lòng thử lại sau.",
    );
    expect(screen.getByTestId("users-search")).toBeInTheDocument();
    expect(screen.queryAllByTestId("users-row")).toHaveLength(0);
  });

  it("hides actions for self and admins (Users UI: Own row and admin rows have no action form)", () => {
    render(
      <Users
        {...base}
        selfId="admin-1"
        users={[
          user({ id: "admin-1", displayName: "me", roles: ["admin"] }),
          user({
            id: "admin-2",
            displayName: "other",
            roles: ["admin", "buyer"],
          }),
          user({ id: "u-3", displayName: "plain", roles: ["buyer"] }),
        ]}
      />,
    );
    const rows = screen.getAllByTestId("users-row");
    expect(rows).toHaveLength(3);
    expect(within(rows[0]).queryByTestId("users-status-form")).toBeNull();
    expect(within(rows[1]).queryByTestId("users-status-form")).toBeNull();
    expect(
      within(rows[2]).getByTestId("users-status-form"),
    ).toBeInTheDocument();
    expect(screen.getAllByTestId("users-status-form")).toHaveLength(1);
  });

  it("hides the form on own row even without the admin role (Users UI: Own row and admin rows have no action form)", () => {
    render(
      <Users
        {...base}
        selfId="u-1"
        users={[user({ id: "u-1", roles: ["buyer"] })]}
      />,
    );
    expect(screen.queryByTestId("users-status-form")).toBeNull();
  });

  it("row form offers the reason list and status choices (Users UI: Rows show the user columns)", () => {
    render(<Users {...base} users={[user({ id: "u-3", roles: ["buyer"] })]} />);
    fireEvent.click(screen.getByRole("button", { name: "Đổi trạng thái" }));
    const form = screen.getByTestId("users-status-form");
    const reason = within(form).getByLabelText("Mã lý do");
    const values = Array.from(reason.querySelectorAll("option"))
      .map((o) => o.getAttribute("value"))
      .filter((v) => v);
    expect(values).toEqual(
      [
        UserStatusReason.POLICY_VIOLATION,
        UserStatusReason.FRAUD,
        UserStatusReason.COUNTERFEIT,
        UserStatusReason.ABUSE,
        UserStatusReason.SCAM,
        UserStatusReason.SPAM,
        UserStatusReason.OTHER,
      ].map(String),
    );

    const reasonLabels = Array.from(reason.querySelectorAll("option"))
      .filter((o) => o.getAttribute("value"))
      .map((o) => o.textContent);
    expect(reasonLabels).toEqual([
      "Vi phạm chính sách",
      "Gian lận",
      "Hàng giả",
      "Lạm dụng",
      "Lừa đảo",
      "Spam",
      "Khác",
    ]);
    const status = within(form).getByLabelText("Trạng thái mới");
    const labels = Array.from(status.querySelectorAll("option")).map(
      (o) => o.textContent,
    );
    expect(labels).toEqual(["Hoạt động", "Hạn chế", "Tạm khóa", "Cấm"]);
    expect(within(form).getByLabelText("Tạm khóa đến")).toBeInTheDocument();
    expect(
      within(form).getByLabelText("Ghi chú (tối đa 500 ký tự)"),
    ).toBeInTheDocument();
    expect(
      within(form).getByRole("button", { name: "Cập nhật trạng thái" }),
    ).toBeInTheDocument();
    expect(form.querySelector('input[name="userId"]')).toHaveValue("u-3");
  });

  it("folds the status form of each row until it is opened (Users UI: The status form of a row starts folded)", () => {
    render(
      <Users {...base} users={[user({ id: "u-3" }), user({ id: "u-4" })]} />,
    );
    const rows = screen.getAllByTestId("users-row");
    const toggle = within(rows[0]).getByRole("button", {
      name: "Đổi trạng thái",
    });
    expect(toggle).toHaveAttribute("aria-expanded", "false");
    for (const form of screen.getAllByTestId("users-status-form"))
      expect(form).not.toBeVisible();

    fireEvent.click(toggle);
    expect(toggle).toHaveAttribute("aria-expanded", "true");
    expect(within(rows[0]).getByTestId("users-status-form")).toBeVisible();
    expect(within(rows[1]).getByTestId("users-status-form")).not.toBeVisible();

    fireEvent.click(toggle);
    expect(within(rows[0]).getByTestId("users-status-form")).not.toBeVisible();
  });

  it("warns that a ban cancels orders (Seller ban: The ban form warns about unshipped orders)", async () => {
    const warning =
      "Cấm sẽ hủy mọi đơn chưa giao của người bán này và hoàn tiền các đơn đã thanh toán. Bỏ cấm không khôi phục đơn đã hủy.";
    render(<Users {...base} users={[user()]} />);
    const select = screen.getByLabelText("Trạng thái mới");
    expect(screen.queryByText(warning)).toBeNull();

    fireEvent.change(select, { target: { value: "banned" } });
    expect(screen.getByText(warning)).toBeInTheDocument();
    expect(select).toHaveAccessibleDescription(warning);

    fireEvent.change(select, { target: { value: "suspended" } });
    expect(screen.queryByText(warning)).toBeNull();
    expect(select).not.toHaveAccessibleDescription();

    fireEvent.change(select, { target: { value: "banned" } });
    fireEvent.change(screen.getByLabelText("Mã lý do"), {
      target: { value: String(UserStatusReason.FRAUD) },
    });
    submitStatus();
    await waitFor(() => expect(screen.queryByText(warning)).toBeNull());
    expect(select).toHaveValue("active");
  });

  it("shows the success message of a status change (Users UI: Admin suspends a buyer from the users page)", async () => {
    const message = "Đã cập nhật trạng thái; đã đăng xuất 2 phiên.";
    vi.mocked(setUserStatusAction).mockResolvedValueOnce({ ok: true, message });
    render(<Users {...base} users={[user({ id: "u-3", status: "active" })]} />);
    const flash = screen.getByTestId("users-flash");
    expect(flash).toBeEmptyDOMElement();

    fireEvent.change(screen.getByLabelText("Trạng thái mới"), {
      target: { value: "suspended" },
    });
    fireEvent.change(screen.getByLabelText("Mã lý do"), {
      target: { value: String(UserStatusReason.FRAUD) },
    });
    submitStatus();

    expect(await within(flash).findByRole("status")).toHaveTextContent(message);
    const sent = vi.mocked(setUserStatusAction).mock.lastCall?.[0];
    expect(sent?.get("userId")).toBe("u-3");
    expect(sent?.get("status")).toBe("suspended");
    expect(sent?.get("reason")).toBe(String(UserStatusReason.FRAUD));
  });

  it("shows the error of a refused status change in place of the earlier success (Users UI: Invalid input or unknown user from the server is reported)", async () => {
    const message = "Đã cập nhật trạng thái; đã đăng xuất 2 phiên.";
    const error = "Không tìm thấy người dùng này; trạng thái không thay đổi.";
    vi.mocked(setUserStatusAction)
      .mockResolvedValueOnce({ ok: true, message })
      .mockResolvedValueOnce({ ok: false, error });
    render(<Users {...base} />);
    const flash = screen.getByTestId("users-flash");
    const form = screen.getByTestId("users-status-form");

    const send = () => {
      fireEvent.change(within(form).getByLabelText("Mã lý do"), {
        target: { value: String(UserStatusReason.FRAUD) },
      });
      submitStatus();
    };
    send();
    expect(await within(flash).findByRole("status")).toHaveTextContent(message);
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());

    send();
    expect(await within(flash).findByRole("alert")).toHaveTextContent(error);
    expect(within(flash).queryByRole("status")).toBeNull();
    expect(flash).not.toHaveTextContent(message);
  });

  it("shows the h1 and the clear-filter control (Users UI: Rows show the user columns)", () => {
    render(<Users {...base} />);
    expect(
      screen.getByRole("heading", { level: 1, name: "Quản lý người dùng" }),
    ).toBeInTheDocument();
    expect(
      within(screen.getByTestId("users-search")).getByText("Xóa bộ lọc"),
    ).toBeInTheDocument();
  });

  it("filter status select offers the proposal labels (Users UI: Rows show the user columns)", () => {
    render(<Users {...base} />);
    const select = within(screen.getByTestId("users-search")).getByLabelText(
      "Trạng thái",
    );
    const labels = Array.from(select.querySelectorAll("option"))
      .filter((o) => o.getAttribute("value"))
      .map((o) => o.textContent);
    expect(labels).toEqual(["Hoạt động", "Hạn chế", "Tạm khóa", "Cấm"]);
  });
});

describe("Users accessibility", () => {
  it("the search and the status forms of two users have no axe violations", async () => {
    render(
      <Users {...base} users={[user(), user({ id: "u-2" })]} nextCursor="c3" />,
    );
    expect(screen.getAllByTestId("users-status-form")).toHaveLength(2);
    expect(await violations(document.body)).toEqual([]);
  });
});
