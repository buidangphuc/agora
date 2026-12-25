import type { Metadata } from "next";

const DEFAULT_SITE_URL = "http://localhost:3000";
const DESCRIPTION_MAX = 160;

export const SITE_NAME = "Agora";

export function siteUrl(): string {
  const raw = process.env.NEXT_PUBLIC_SITE_URL || DEFAULT_SITE_URL;
  return raw.replace(/\/+$/, "");
}

export function absoluteUrl(path: string): string {
  return `${siteUrl()}${path.startsWith("/") ? path : `/${path}`}`;
}

function clip(text: string): string {
  const flat = text.replace(/\s+/g, " ").trim();
  return flat.length <= DESCRIPTION_MAX
    ? flat
    : flat.slice(0, DESCRIPTION_MAX).trimEnd();
}

export function pageMetadata(input: {
  title: string;
  description: string;
  path: string;
  type?: "website" | "product";
  image?: string;
}): Metadata {
  const description = clip(input.description);
  const url = absoluteUrl(input.path);
  const product = input.type === "product";
  const openGraph = {
    ...(product ? {} : { type: "website" as const }),
    siteName: SITE_NAME,
    title: input.title,
    description,
    url,
    ...(input.image ? { images: [input.image] } : {}),
  };
  return {
    title: input.title,
    description,
    alternates: { canonical: url },
    openGraph,
    ...(product ? { other: { "og:type": "product" } } : {}),
  };
}

export function productJsonLd(input: {
  title: string;
  description: string;
  path: string;
  images: string[];
  price: number;
  inStock: boolean;
  rating: { averageRating: number; reviewCount: number };
}): string {
  const url = absoluteUrl(input.path);
  const product = {
    "@context": "https://schema.org",
    "@type": "Product",
    name: input.title,
    description: clip(input.description),
    ...(input.images.length > 0
      ? {
          image: input.images.map((src) =>
            src.startsWith("/") ? absoluteUrl(src) : src,
          ),
        }
      : {}),
    url,
    offers: {
      "@type": "Offer",
      url,
      price: input.price,
      priceCurrency: "VND",
      availability: `https://schema.org/${input.inStock ? "InStock" : "OutOfStock"}`,
    },
    ...(input.rating.reviewCount > 0
      ? {
          aggregateRating: {
            "@type": "AggregateRating",
            ratingValue: input.rating.averageRating,
            reviewCount: input.rating.reviewCount,
          },
        }
      : {}),
  };
  return JSON.stringify(product).replace(/</g, "\\u003c");
}
