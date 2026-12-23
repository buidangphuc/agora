import { revalidatePath } from "next/cache";
import { beforeEach, describe, expect, it, vi } from "vitest";

import {
  DigestFrequency,
  markAllNotificationsRead,
  markNotificationRead,
  subscribeAlert,
  unsubscribeAlert,
  updateNotificationPrefs,
} from "@/lib/gateway/notification";

import {
  markAllNotificationsReadAction,
  markNotificationReadAction,
  removeAlertSubscriptionAction,
  subscribeAlertAction,
  updateNotificationPrefsAction,
} from "./actions";

vi.mock("@/lib/gateway/notification", () => ({
  DigestFrequency: { OFF: 0, DAILY: 1, WEEKLY: 2 },
  markAllNotificationsRead: vi.fn(),
  markNotificationRead: vi.fn(),
  subscribeAlert: vi.fn(),
  unsubscribeAlert: vi.fn(),
  updateNotificationPrefs: vi.fn(),
}));

const GENERIC = "Có lỗi xảy ra. Vui lòng tải lại trang và thử lại.";

beforeEach(() => vi.clearAllMocks());

describe("markNotificationReadAction", () => {
  it("marks the one notification and revalidates /notifications", async () => {
    vi.mocked(markNotificationRead).mockResolvedValue(undefined);
    await expect(markNotificationReadAction("n1")).resolves.toEqual({
      ok: true,
    });
    expect(markNotificationRead).toHaveBeenCalledTimes(1);
    expect(markNotificationRead).toHaveBeenCalledWith("n1");
    expect(revalidatePath).toHaveBeenCalledWith("/notifications");
  });

  it("refuses an empty id without a gateway call", async () => {
    for (const id of ["", undefined, null]) {
      await expect(markNotificationReadAction(id as string)).resolves.toEqual({
        ok: false,
        error: GENERIC,
      });
    }
    expect(markNotificationRead).not.toHaveBeenCalled();
    expect(markAllNotificationsRead).not.toHaveBeenCalled();
    expect(revalidatePath).not.toHaveBeenCalled();
  });

  it("resolves with { ok: false, error } on a gateway error", async () => {
    vi.mocked(markNotificationRead).mockRejectedValue(new Error("down"));
    await expect(markNotificationReadAction("n1")).resolves.toEqual({
      ok: false,
      error: GENERIC,
    });
    expect(revalidatePath).not.toHaveBeenCalled();
  });
});

describe("markAllNotificationsReadAction", () => {
  it("marks all notifications and revalidates /notifications", async () => {
    vi.mocked(markAllNotificationsRead).mockResolvedValue(undefined);
    await expect(markAllNotificationsReadAction()).resolves.toEqual({
      ok: true,
    });
    expect(markAllNotificationsRead).toHaveBeenCalledTimes(1);
    expect(revalidatePath).toHaveBeenCalledWith("/notifications");
  });

  it("resolves with { ok: false, error } on a gateway error", async () => {
    vi.mocked(markAllNotificationsRead).mockRejectedValue(new Error("down"));
    await expect(markAllNotificationsReadAction()).resolves.toEqual({
      ok: false,
      error: GENERIC,
    });
    expect(revalidatePath).not.toHaveBeenCalled();
  });
});

describe("updateNotificationPrefsAction", () => {
  it("saves, revalidates /notifications and returns ok", async () => {
    vi.mocked(updateNotificationPrefs).mockResolvedValue({} as never);
    const res = await updateNotificationPrefsAction(
      { ORDER: true },
      DigestFrequency.DAILY,
    );
    expect(res).toEqual({ ok: true });
    expect(updateNotificationPrefs).toHaveBeenCalledWith(
      { ORDER: true },
      DigestFrequency.DAILY,
    );
    expect(revalidatePath).toHaveBeenCalledWith("/notifications");
  });

  it("resolves with { ok: false, error } on a gateway error", async () => {
    vi.mocked(updateNotificationPrefs).mockRejectedValue(new Error("down"));
    await expect(
      updateNotificationPrefsAction({}, DigestFrequency.OFF),
    ).resolves.toEqual({ ok: false, error: GENERIC });
    expect(revalidatePath).not.toHaveBeenCalled();
  });
});

describe("removeAlertSubscriptionAction", () => {
  it("unsubscribes and revalidates the notifications and listing pages", async () => {
    vi.mocked(unsubscribeAlert).mockResolvedValue(undefined);
    await expect(removeAlertSubscriptionAction("s1", "l1")).resolves.toEqual({
      ok: true,
    });
    expect(revalidatePath).toHaveBeenCalledWith("/notifications");
    expect(revalidatePath).toHaveBeenCalledWith("/listing/l1");
  });

  it("resolves with { ok: false, error } on a gateway error", async () => {
    vi.mocked(unsubscribeAlert).mockRejectedValue(new Error("gone"));
    await expect(removeAlertSubscriptionAction("s1")).resolves.toEqual({
      ok: false,
      error: GENERIC,
    });
  });
});

describe("subscribeAlertAction", () => {
  it("subscribes the listing with the type and returns the subscription id", async () => {
    vi.mocked(subscribeAlert).mockResolvedValue({ id: "s7" } as never);
    await expect(subscribeAlertAction("l1", 2 as never)).resolves.toEqual({
      ok: true,
      subscriptionId: "s7",
    });
    expect(subscribeAlert).toHaveBeenCalledWith("l1", 2);
    expect(revalidatePath).toHaveBeenCalledWith("/notifications");
    expect(revalidatePath).toHaveBeenCalledWith("/listing/l1");
  });
});
