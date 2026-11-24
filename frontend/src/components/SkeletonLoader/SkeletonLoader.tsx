import "./SkeletonLoader.css";

type Shape = "text" | "row" | "card" | "badge";

export default function SkeletonLoader({
  shape = "row",
  count = 1,
  label = "Loading…",
}: {
  shape?: Shape;
  count?: number;
  label?: string;
}) {
  return (
    <div className="skeleton-group" role="status" aria-label={label}>
      {Array.from({ length: count }, (_, i) => (
        <span key={i} className={`skeleton skeleton-${shape}`} aria-hidden="true" />
      ))}
    </div>
  );
}