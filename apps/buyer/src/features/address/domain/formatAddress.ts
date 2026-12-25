/** One-line address; a plain module so server and client components can share it. */
export function formatAddress(a: {
  street: string;
  wardName: string;
  provinceName: string;
}): string {
  return [a.street, a.wardName, a.provinceName].filter(Boolean).join(", ");
}
