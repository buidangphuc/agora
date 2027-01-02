export function ListingPictures({
  title,
  urls,
  large,
}: {
  title: string;
  urls: string[];
  large?: boolean;
}) {
  if (urls.length === 0) {
    return <span className="text-sm text-text-secondary">Không có ảnh</span>;
  }
  return (
    <span className="flex flex-wrap gap-2">
      {urls.map((url, i) => (
        <a key={url} href={url} target="_blank" rel="noopener noreferrer">
          <img
            src={url}
            alt={`Ảnh ${i + 1} của ${title}`}
            className={
              large
                ? "h-48 w-48 rounded-md object-contain"
                : "h-16 w-16 rounded-md object-cover"
            }
          />
        </a>
      ))}
    </span>
  );
}
