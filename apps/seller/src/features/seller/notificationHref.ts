import { buyerAppUrl } from "@/lib/apps";

export function notificationHref(linkUrl: string): string {
  if (!linkUrl) return "#";
  return /^\/chat(?:[/?#]|$)/.test(linkUrl) ? buyerAppUrl(linkUrl) : linkUrl;
}
