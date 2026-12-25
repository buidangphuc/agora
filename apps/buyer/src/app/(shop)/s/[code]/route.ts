import { type NextRequest, NextResponse } from "next/server";

import { isSecureRequest } from "@/lib/gateway/session-cookie";
import { resolveShareLink } from "@/lib/gateway/sharing";
import { ShareTargetType } from "@fe-platform/contract/platform/sharing/v1/sharing_pb";

export const dynamic = "force-dynamic";

const REFERRAL_COOKIE = "agora_ref";
const REFERRAL_MAX_AGE_S = 604800;
const REFERRAL_ID_RE = /^[A-Za-z0-9_-]{1,32}$/;

function utmQuery(utm: Record<string, string>, lead?: [string, string]) {
  const params = new URLSearchParams();
  if (lead) params.set(lead[0], lead[1]);
  for (const key of Object.keys(utm).sort()) {
    if (key.startsWith("utm_")) params.set(key, utm[key]);
  }
  const q = params.toString();
  return q ? `?${q}` : "";
}

function unknownTarget(_target: never) {
  return new NextResponse(null, { status: 307, headers: { Location: "/" } });
}

export async function GET(
  request: NextRequest,
  { params }: { params: Promise<{ code: string }> },
) {
  const { code } = await params;
  const to = (path: string) =>
    new NextResponse(null, { status: 307, headers: { Location: path } });

  let link: Awaited<ReturnType<typeof resolveShareLink>>;
  try {
    link = await resolveShareLink(code);
  } catch {
    return to("/");
  }
  if (!link) return to("/");

  switch (link.target) {
    case ShareTargetType.LISTING:
      return to(
        `/listing/${encodeURIComponent(link.targetId)}${utmQuery(link.utm)}`,
      );
    case ShareTargetType.SHOP:
    case ShareTargetType.SELLER:
      return to(
        `/shop/${encodeURIComponent(link.targetId)}${utmQuery(link.utm)}`,
      );
    case ShareTargetType.REFERRAL: {
      if (!REFERRAL_ID_RE.test(link.targetId)) return to("/");
      const res = to(`/register${utmQuery(link.utm, ["ref", link.targetId])}`);
      res.cookies.set(REFERRAL_COOKIE, link.targetId, {
        httpOnly: true,
        sameSite: "lax",
        path: "/",
        maxAge: REFERRAL_MAX_AGE_S,
        secure: isSecureRequest(request.headers),
      });
      return res;
    }
    case ShareTargetType.UNSPECIFIED:
      return to("/");
    default:
      return unknownTarget(link.target);
  }
}
