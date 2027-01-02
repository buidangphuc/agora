import {
  NO_PAGE_PERMISSION,
  NO_PERMISSION_TITLE,
} from "@fe-platform/contract/views/access";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Result } from "@fe-platform/ui/adapters/Result";

export const FORBIDDEN_TITLE = NO_PERMISSION_TITLE;

export function ForbiddenView({
  onLogout,
}: {
  onLogout: () => Promise<void>;
}) {
  return (
    <main className="mx-auto w-full max-w-page px-4 py-10">
      <Result
        status="403"
        title={FORBIDDEN_TITLE}
        subTitle={NO_PAGE_PERMISSION}
        extra={
          <form action={onLogout}>
            <Button type="submit">Đăng xuất</Button>
          </form>
        }
      />
    </main>
  );
}
