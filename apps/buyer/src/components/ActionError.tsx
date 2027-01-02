export function ActionError({
  message,
  floating = false,
}: {
  message: string;
  floating?: boolean;
}) {
  if (!message) return null;
  return (
    <p
      role="alert"
      className={
        floating
          ? "absolute right-0 top-full z-10 mt-1 w-40 rounded-md border border-border-subtle bg-surface-card p-2 text-left text-xs text-danger shadow-lg"
          : "w-full text-sm text-danger"
      }
    >
      {message}
    </p>
  );
}
