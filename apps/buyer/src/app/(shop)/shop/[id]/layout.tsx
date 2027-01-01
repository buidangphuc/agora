import { headers } from "next/headers";
import { redirect } from "next/navigation";
import type { ReactNode } from "react";

import { shopHref } from "@/lib/gateway/shops";

import { resolveShop } from "./data";

export default async function ShopAddressLayout(props: {
  children: ReactNode;
  params: Promise<{ id: string }>;
}) {
  const { id } = await props.params;
  const found = await resolveShop(id);
  if (found.kind === "found" && found.shop.shopId !== id) {
    const path = (await headers()).get("x-pathname") ?? "";
    const query = path.includes("?") ? path.slice(path.indexOf("?")) : "";
    redirect(shopHref(found.shop.ownerId, found.shop.shopId) + query);
  }
  return props.children;
}
