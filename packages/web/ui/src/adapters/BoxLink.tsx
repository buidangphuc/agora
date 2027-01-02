import NextLink from "next/link";
import type { ComponentProps } from "react";

export type BoxLinkProps = ComponentProps<typeof NextLink>;

/** A link that the screen lays out itself: a card, a row, a tile or a menu entry. Use Link for a link in a sentence or one drawn as a button. */
export function BoxLink(props: BoxLinkProps) {
  return <NextLink {...props} />;
}
