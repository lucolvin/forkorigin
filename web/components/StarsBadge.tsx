import { formatStarCount } from "@/lib/api";

type StarsBadgeProps = {
  stars?: number | null;
};

export function StarsBadge({ stars }: StarsBadgeProps) {
  const label = formatStarCount(stars);
  if (!label) return null;

  return (
    <span className="badge badge--stars" title={`${stars?.toLocaleString()} stars`}>
      <span className="star" aria-hidden="true">
        ★
      </span>
      {label}
    </span>
  );
}
