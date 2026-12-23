import "server-only";
import { redirect } from "next/navigation";
import { loginPath } from "./return-url";

export function redirectToLogin(returnTo?: string | null): never {
  redirect(loginPath(returnTo));
}
