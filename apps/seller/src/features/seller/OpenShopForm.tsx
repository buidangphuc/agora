"use client";

import { useAsyncAction } from "@fe-platform/ui";
import { useState } from "react";

import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Card, CardContent } from "@fe-platform/ui/adapters/Card";
import { Input } from "@fe-platform/ui/adapters/Input";

import { ShopPlaceFields } from "./ShopPlaceFields";
import { openShopAction } from "./actions";
import { SHOP_NAME_MAX, validateShopName } from "./domain/shopName";
import { placeErrors } from "./domain/shopProfile";

export function OpenShopForm() {
  const [name, setName] = useState("");
  const [place, setPlace] = useState({ province: 0, wardCode: "" });
  const [submitted, setSubmitted] = useState(false);
  const [serverError, setServerError] = useState("");
  const { isRunning: pending, run } = useAsyncAction();

  const nameError = submitted ? validateShopName(name) : null;

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setSubmitted(true);
    setServerError("");
    if (validateShopName(name) || Object.keys(placeErrors(place)).length > 0) {
      return;
    }
    const ran = await run(() => openShopAction({ name, ...place }));
    if (ran.ok && !ran.value.ok) setServerError(ran.value.error);
  }

  return (
    <Card>
      <CardContent>
        <form onSubmit={submit} noValidate className="max-w-xl space-y-4">
          <Input
            required
            label="Tên gian hàng"
            id="shop-display-name"
            name="name"
            maxLength={SHOP_NAME_MAX}
            value={name}
            disabled={pending}
            error={nameError ?? undefined}
            onChange={(e) => setName(e.target.value)}
          />
          <ShopPlaceFields
            value={place}
            onChange={setPlace}
            errors={submitted ? placeErrors(place) : {}}
          />
          {serverError && <Alert type="error" description={serverError} />}
          <Button type="submit" isLoading={pending}>
            Mở gian hàng
          </Button>
        </form>
      </CardContent>
    </Card>
  );
}
