import { revalidatePath } from "next/cache";
import { beforeEach, describe, expect, it, vi } from "vitest";

import {
  DigestFrequency,
  subscribeAlert,
  unsubscribeAlert,
  updateNotificationPrefs,
} from "@/lib/gateway/notification";

import {
  removeAlertSubscriptionAction,
  subscribeAlertAction,
  updateNotificationPrefsAction,
} from "./actions";

vi.mock("@/lib/gateway/notification", () => ({
  DigestFrequency: { OFF: 0, DAILY: 1, WEEKLY: 2 },
  subscribeAlert: vi.fn(),
  unsubscribeAlert: vi.fn(),
  updateNotificationPrefs: vi.fn(),
}));

const GENERIC = "Có lỗi xảy ra. Vui lòng tải lại trang và thử lại.";

beforeEach(() => vi.clearAllMocks());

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
