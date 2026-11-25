"use client";

import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import { displayLicense, forgeUrl, normalizeRepoQuery } from "@/lib/api";
import {
  PAGE_SIZE,
  searchReposClient,
  totalPages,
  type SearchResult,
} from "@/lib/client-api";
import { Pagination } from "./Pagination";
import { StarsBadge } from "./StarsBadge";
import { TerminalLoader } from "./TerminalLoader";

type RepoSearchProps = {
  initialQuery?: string;
  initialSpdx?: string;
  title?: string;
  browseAll?: boolean;
  onActiveChange?: (active: boolean) => void;
};

export function RepoSearch({
  initialQuery = "",
  initialSpdx = "",
  title,
  browseAll = false,
  onActiveChange,
}: RepoSearchProps) {
  const [query, setQuery] = useState(initialQuery);
  const [debouncedQuery, setDebouncedQuery] = useState(initialQuery);
  const [page, setPage] = useState(1);
  const [result, setResult] = useState<SearchResult | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    const timer = setTimeout(() => {
      setDebouncedQuery(query.trim());
      setPage(1);
    }, 300);
    return () => clearTimeout(timer);
  }, [query]);

  const fetchResults = useCallback(async () => {
    if (!debouncedQuery && !initialSpdx && !browseAll) {
      setResult(null);
      return;
    }

    setLoading(true);
    setError(null);
    try {
      const data = await searchReposClient({
        q: debouncedQuery || undefined,
        spdx: initialSpdx || undefined,
        page,
      });
      setResult(data);
    } catch {
      setError("Could not load results.");
      setResult({ repos: [], total: 0, page: 1 });
    } finally {
      setLoading(false);
    }
  }, [debouncedQuery, initialSpdx, page, browseAll]);

  useEffect(() => {
    fetchResults();
  }, [fetchResults]);

  const pages = result ? totalPages(result.total) : 1;
  const showResults = Boolean(debouncedQuery || initialSpdx || browseAll);
  const isFiltering = Boolean(debouncedQuery || initialSpdx);
  const heading = title ?? (debouncedQuery ? "Results" : "All repositories");

  useEffect(() => {
    onActiveChange?.(isFiltering);
  }, [isFiltering, onActiveChange]);

  return (
    <>
      <div className="search-form">
        <input
          type="search"
          value={query}
          onChange={(e) => {
            const v = e.target.value;
            const looksLikeUrl =
              /^https?:\/\//i.test(v) ||
              /(?:github|gitlab|bitbucket)\.(?:com|org)\//i.test(v);
            setQuery(looksLikeUrl ? normalizeRepoQuery(v) : v);
          }}
          placeholder="Filter repos, or paste a GitHub URL…"
          aria-label="Search repositories"
          autoComplete="off"
        />
        {query && (
          <button
            type="button"
            className="search-clear"
            onClick={() => setQuery("")}
            aria-label="Clear search"
          >
            Clear
          </button>
        )}
      </div>

      {initialSpdx && (
        <p className="search-filter-note">
          Filtering by license: <span className="badge">{initialSpdx}</span>
        </p>
      )}

      {showResults && (
        <section className="search-results">
          <div className="search-results-header">
            <div>
              <h2>{heading}</h2>
              {result && (
                <div className="search-summary">
                  {result.total} total
                  {result.total > 0 && (
                    <>
                      {" · "}showing {(result.page - 1) * PAGE_SIZE + 1}-
                      {Math.min(result.page * PAGE_SIZE, result.total)}
                    </>
                  )}
                </div>
              )}
            </div>
          </div>

          {loading && (
            <TerminalLoader
              label={`querying ${initialSpdx ? `${initialSpdx} ` : ""}repositories`}
            />
          )}

          {!loading && error && <p className="empty">{error}</p>}

          {!loading && !error && result?.repos.length === 0 && (
            <p className="empty">No repositories found.</p>
          )}

          {!loading && result && result.repos.length > 0 && (
            <>
              <ul className="repo-list">
                {result.repos.map((repo) => (
                  <li key={repo.id} className="repo-item">
                    <h3>
                      <Link
                        href={`/repos/${repo.forge}/${repo.owner}/${repo.name}`}
                      >
                        {repo.owner}/{repo.name}
                      </Link>
                    </h3>
                    <div className="repo-meta">
                      <span className="badge">{repo.forge}</span>
                      <StarsBadge stars={repo.stars} />
                      {repo.current_spdx && (
                        <>
                          {" · "}
                          <span className="badge">
                            {displayLicense(
                              repo.current_spdx,
                              repo.current_license
                            )}
                          </span>
                        </>
                      )}
                      {repo.scan_status && <> · {repo.scan_status}</>}
                      {" · "}
                      <a
                        className="repo-gh"
                        href={forgeUrl(repo)}
                        target="_blank"
                        rel="noopener noreferrer"
                      >
                        {repo.forge} ↗
                      </a>
                    </div>
                  </li>
                ))}
              </ul>

              <Pagination
                page={result.page}
                totalPages={pages}
                onPageChange={setPage}
              />
            </>
          )}
        </section>
      )}
    </>
  );
}
