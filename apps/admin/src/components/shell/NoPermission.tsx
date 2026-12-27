import { logoutAction } from "@/features/auth/actions";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Result } from "@fe-platform/ui/adapters/Result";

export function NoPermission() {
  return (
    <main className="mx-auto w-full max-w-page px-4 py-10">
      <Result
        status="403"
        title="Tài khoản chưa được giao quyền"
        extra={
          <form action={logoutAction}>
            <Button type="submit">Đăng xuất</Button>
          </form>
        }
      />
    </main>
  );
}
