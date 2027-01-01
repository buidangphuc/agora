"use client";

import { startTransition, useActionState } from "react";

import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Card } from "@fe-platform/ui/adapters/Card";
import { Input } from "@fe-platform/ui/adapters/Input";

import { PayoutsTable } from "./PayoutsTable";
import { type PayoutSearchState, findPayoutAction } from "./payoutActions";

const initial: PayoutSearchState = { code: "", rows: null, error: "" };

export function PayoutSearch({
  linkUsers,
  linkWallets,
  canDecide,
}: {
  linkUsers: boolean;
  linkWallets: boolean;
  canDecide: boolean;
}) {
  const [state, action, pending] = useActionState(findPayoutAction, initial);

  function again() {
    const form = new FormData();
    form.set("code", state.code);
    startTransition(() => action(form));
  }

  return (
    <div className="space-y-3">
      <form action={action} className="flex flex-wrap items-end gap-2">
        <Input
          label="Tìm theo mã chuyển khoản"
          id="payout-code"
          name="code"
          autoComplete="off"
          defaultValue={state.typed ?? state.code}
          error={state.codeError}
        />
        <Button type="submit" variant="outline" disabled={pending}>
          Tìm
        </Button>
      </form>
      {state.error ? <Alert type="error" description={state.error} /> : null}
      {state.rows ? (
        <section className="space-y-2">
          <h2 className="text-lg font-semibold text-text-primary">
            Kết quả tìm
          </h2>
          <Card>
            <PayoutsTable
              caption="Kết quả tìm"
              emptyText="Không có yêu cầu rút tiền nào với mã chuyển khoản này."
              rows={state.rows}
              view="SEARCH"
              linkUsers={linkUsers}
              linkWallets={linkWallets}
              canDecide={canDecide}
              now={0}
              onDone={again}
            />
          </Card>
        </section>
      ) : null}
    </div>
  );
}
