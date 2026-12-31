import { UserStatusReason } from "@fe-platform/contract/platform/identity/v1/identity_pb";
import { cleanup, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("./userActions", () => ({
  setUserStatusAction: vi.fn(async () => ({ ok: true, message: "" })),
}));

import type { AdminUserView } from "@/lib/gateway/users";

import { Users } from "./Users";

afterEach(cleanup);

const user = (
  id: string,
  displayName: string,
  roles: string[],
): AdminUserView => ({
  id,
  displayName,
  loginHint: "",
  roles,
  status: "active",
  statusReason: UserStatusReason.UNSPECIFIED,
  statusUntil: "",
});

describe("UsersView staff rows", () => {
  it("staff have a link and no form", () => {
    render(
      <Users
        users={[
          user("u-buyer", "An", ["buyer"]),
          user("u-staff", "Lan", ["staff"]),
          user("u-admin", "Chủ", ["admin"]),
        ]}
        nextCursor=""
        filters={{ query: "", status: undefined, cursor: "" }}
        selfId="admin-1"
        canSetStatus
        canLinkStaff
      />,
    );
    const rows = screen.getAllByTestId("users-row");
    expect(
      within(rows[0]).getByTestId("users-status-form"),
    ).toBeInTheDocument();
    expect(screen.getAllByTestId("users-status-form")).toHaveLength(1);
    expect(screen.queryByRole("link", { name: "An" })).toBeNull();
    for (const [name, id] of [
      ["Lan", "u-staff"],
      ["Chủ", "u-admin"],
    ]) {
      expect(screen.getByRole("link", { name })).toHaveAttribute(
        "href",
        `/admin/staff/${id}`,
      );
    }
  });

  it("links each account to its customer page", () => {
    render(
      <Users
        users={[user("u-buyer", "An", ["buyer"])]}
        nextCursor=""
        filters={{ query: "", status: undefined, cursor: "" }}
        selfId="member-1"
        canSetStatus={false}
        canLinkStaff={false}
      />,
    );
    expect(screen.getByRole("link", { name: "u-buyer" })).toHaveAttribute(
      "href",
      "/admin/customers/u-buyer",
    );
  });

  it("staff have no link without staff.manage", () => {
    render(
      <Users
        users={[
          user("u-staff", "Lan", ["staff"]),
          user("u-admin", "Chủ", ["admin"]),
        ]}
        nextCursor=""
        filters={{ query: "", status: undefined, cursor: "" }}
        selfId="member-1"
        canSetStatus
        canLinkStaff={false}
      />,
    );
    expect(screen.getByText("Lan")).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Lan" })).toBeNull();
    expect(screen.queryByRole("link", { name: "Chủ" })).toBeNull();
    expect(screen.queryByTestId("users-status-form")).toBeNull();
  });
});
