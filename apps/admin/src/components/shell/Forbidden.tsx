import { logoutAction } from "@/features/auth/actions";

import { ForbiddenView } from "./ForbiddenView";

export function Forbidden() {
  return <ForbiddenView onLogout={logoutAction} />;
}
