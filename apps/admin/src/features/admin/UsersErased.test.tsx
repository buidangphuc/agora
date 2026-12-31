import { UserStatusReason } from "@fe-platform/contract/platform/identity/v1/identity_pb";
import { render, screen, within } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

vi.mock("./userActions", () => ({ setUserStatusAction: vi.fn() }));

import type { AdminUserView } from "@/lib/gateway/users";

import { Users } from "./Users";

const user = (id: string, status: AdminUserView["status"]): AdminUserView => ({
  id,
  displayName: `name-${id}`,
  loginHint: "",
  roles: ["buyer"],
  status,
  statusReason: UserStatusReason.UNSPECIFIED,
  statusUntil: "",
});

describe("Users with an erased account", () => {
  it("says that a status is unknown and offers no status form for it", () => {
    render(
      <Users
        users={[user("u-9", "unknown")]}
        nextCursor=""
        filters={{ query: "", status: undefined, cursor: "" }}
        selfId="admin-1"
        canSetStatus
        canLinkStaff
      />,
    );
    const row = screen.getByTestId("users-row");
    expect(within(row).getByText("Không xác định")).toBeInTheDocument();
    expect(within(row).queryByTestId("users-status-form")).toBeNull();
  });

  it("labels the erased account and offers no status form for it", () => {
    render(
      <Users
        users={[user("u-1", "deleted"), user("u-2", "active")]}
        nextCursor=""
        filters={{ query: "", status: undefined, cursor: "" }}
        selfId="admin-1"
        canSetStatus
        canLinkStaff
      />,
    );
    const [erased, active] = screen.getAllByTestId("users-row");
    expect(within(erased).getByText("Đã xóa")).toBeInTheDocument();
    expect(within(erased).queryByText("Hoạt động")).toBeNull();
    expect(within(erased).queryByTestId("users-status-form")).toBeNull();
    expect(within(active).queryByText("Đã xóa")).toBeNull();
    expect(within(active).getByTestId("users-status-form")).toBeInTheDocument();
  });
});
