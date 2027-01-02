export const WORK_NAV_COOKIE = "work_nav_folded";

export function isWorkNavFolded(cookieValue: string | undefined): boolean {
  return cookieValue === "1";
}

export function currentHref(
  hrefs: string[],
  pathname: string,
): string | undefined {
  let best: string | undefined;
  let length = -1;
  for (const href of hrefs) {
    const path = href.split(/[?#]/)[0] ?? "";
    const matches =
      pathname === path || pathname.startsWith(`${path.replace(/\/$/, "")}/`);
    const segments = path === "/" ? 0 : path.length;
    if (matches && (path !== "/" || pathname === "/") && segments > length) {
      best = href;
      length = segments;
    }
  }
  return best;
}
