const SEPARATOR = "~";
export const UNREAD_FROM_START = "*";

export function joinQueueCursor(listing: string, review: string): string {
  return review ? `${listing}${SEPARATOR}${review}` : listing;
}

export function splitQueueCursor(cursor: string): [string, string] {
  const [listing = "", review = ""] = cursor.split(SEPARATOR);
  return [listing, review];
}
