"use client";

import { useState } from "react";

import { type UserFlash, UsersView, type UsersViewProps } from "./UsersView";
import { setUserStatusAction } from "./userActions";

export function Users(props: Omit<UsersViewProps, "flash" | "onSetStatus">) {
  const [flash, setFlash] = useState<UserFlash | null>(null);

  async function setStatus(fd: FormData) {
    const res = await setUserStatusAction(fd);
    setFlash(
      res.ok ? { ok: true, text: res.message } : { ok: false, text: res.error },
    );
    return res.ok ? { ok: true as const } : res;
  }

  return <UsersView {...props} flash={flash} onSetStatus={setStatus} />;
}
