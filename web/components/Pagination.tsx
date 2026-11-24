"use client";

import Link from "next/link";

type PaginationProps = {
  page: number;
  totalPages: number;
  onPageChange?: (page: number) => void;
  /** When set, renders links instead of buttons (for server-rendered pages). */
  hrefBase?: string;
};

export function Pagination({
  page,
  totalPages,
  onPageChange,
  hrefBase,
}: PaginationProps) {
  if (totalPages <= 1) return null;

  const pages = buildPageList(page, totalPages);

  return (
    <nav className="pagination" aria-label="Pagination">
      <PageControl
        label="Previous"
        targetPage={page - 1}
        disabled={page <= 1}
        onPageChange={onPageChange}
        hrefBase={hrefBase}
      />

      <div className="pagination-pages">
        {pages.map((p, i) =>
          p === "…" ? (
            <span key={`ellipsis-${i}`} className="pagination-ellipsis">
              …
            </span>
          ) : (
            <PageControl
              key={p}
              label={String(p)}
              targetPage={p as number}
              disabled={false}
              active={p === page}
              onPageChange={onPageChange}
              hrefBase={hrefBase}
            />
          )
        )}
      </div>

      <PageControl
        label="Next"
        targetPage={page + 1}
        disabled={page >= totalPages}
        onPageChange={onPageChange}
        hrefBase={hrefBase}
      />
    </nav>
  );
}

type PageControlProps = {
  label: string;
  targetPage: number;
  disabled: boolean;
  active?: boolean;
  onPageChange?: (page: number) => void;
  hrefBase?: string;
};

function PageControl({
  label,
  targetPage,
  disabled,
  active,
  onPageChange,
  hrefBase,
}: PageControlProps) {
  const className = `pagination-btn${active ? " active" : ""}`;

  if (hrefBase && !disabled) {
    return (
      <Link
        href={pageHref(hrefBase, targetPage)}
        className={className}
        aria-current={active ? "page" : undefined}
      >
        {label}
      </Link>
    );
  }

  return (
    <button
      type="button"
      className={className}
      disabled={disabled}
      onClick={() => onPageChange?.(targetPage)}
      aria-current={active ? "page" : undefined}
    >
      {label}
    </button>
  );
}

function pageHref(base: string, page: number): string {
  if (page <= 1) return base;
  const sep = base.includes("?") ? "&" : "?";
  return `${base}${sep}page=${page}`;
}

function buildPageList(current: number, total: number): (number | "…")[] {
  if (total <= 7) {
    return Array.from({ length: total }, (_, i) => i + 1);
  }

  const pages: (number | "…")[] = [1];

  if (current > 3) pages.push("…");

  const start = Math.max(2, current - 1);
  const end = Math.min(total - 1, current + 1);

  for (let i = start; i <= end; i++) pages.push(i);

  if (current < total - 2) pages.push("…");

  pages.push(total);
  return pages;
}
