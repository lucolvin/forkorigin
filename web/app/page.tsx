import Link from "next/link";
import { displayLicense, forgeUrl, getRecent, getStats } from "@/lib/api";
import { PAGE_SIZE, totalPages } from "@/lib/client-api";
import { Pagination } from "@/components/Pagination";
import { StarsBadge } from "@/components/StarsBadge";

// Cache the homepage's stats + recent-changes queries for 60s instead of
// hitting the DB (three whole-table scans) on every request. The fetch layer
// already sets `next: { revalidate: 60 }`; `force-dynamic` was overriding it.
export const revalidate = 60;

export default async function HomePage({
  searchParams,
}: {
  searchParams: { page?: string };
}) {
  const page = Math.max(1, parseInt(searchParams.page ?? "1", 10) || 1);

  const [stats, recent] = await Promise.all([
    getStats().catch(() => ({
      repo_count: 0,
      license_event_count: 0,
      recent_changes: 0,
    })),
    getRecent(PAGE_SIZE, page).catch(() => ({
      items: [],
      total: 0,
      page: 1,
      limit: PAGE_SIZE,
    })),
  ]);

  const pages = totalPages(recent.total);
  const latest = recent.items?.[0];

  return (
    <>
      {latest && (
        <div className="ticker">
          <span className="ticker-dot" aria-hidden="true" />
          <span className="label">LATEST</span>
          <Link href={`/repos/${latest.repo.forge}/${latest.repo.owner}/${latest.repo.name}`}>
            {latest.repo.owner}/{latest.repo.name}
          </Link>
          <span className="muted">
            {displayLicense(latest.event.spdx_id, latest.event.matched_license)}
          </span>
          <span className="muted">
            · {new Date(latest.event.committed_at).toLocaleDateString()}
          </span>
        </div>
      )}

      <section className="stats-row">
        <div className="stat-card">
          <div className="value">{stats.repo_count}</div>
          <div className="label">Repositories</div>
        </div>
        <div className="stat-card">
          <div className="value">{stats.license_event_count}</div>
          <div className="label">License events</div>
        </div>
        <div className="stat-card">
          <div className="value">{stats.recent_changes}</div>
          <div className="label">Changes (30d)</div>
        </div>
      </section>

      <section className="hero">
        <div className="hero-path">
          ~/ <span className="accent">forkorigin</span> ${" "}
          <span style={{ color: "var(--muted)" }}>query --recent-changes</span>
        </div>
        <h1>OSS license history directory</h1>
        <p>Track how open-source projects change their declared license over time — every transition, with the commit that made it.</p>

        <div className="hero-actions">
          <Link href="/search" className="hero-button">
            Search all sources
          </Link>
        </div>

        <div className="chips">
          {["MIT", "Apache-2.0", "GPL-3.0", "BSD-3-Clause", "ISC"].map((id) => (
            <Link key={id} href={`/licenses/${id}`} className="chip">
              {id}
            </Link>
          ))}
        </div>
      </section>

      <section className="home-recent">
        <div className="section-header">
          <div>
            <h2>Recent license changes</h2>
            <p className="section-subtitle">
              A firehose of the newest detected license events across tracked projects.
            </p>
            {recent.total > 0 && (
              <div className="search-summary">
                {recent.total} total · showing{" "}
                {(recent.page - 1) * PAGE_SIZE + 1}-
                {Math.min(recent.page * PAGE_SIZE, recent.total)}
              </div>
            )}
          </div>
        </div>

        {recent.items?.length ? (
          <>
            <ul className="repo-list">
              {recent.items.map(({ repo, event }) => (
                <li key={event.id} className="repo-item">
                  <h3>
                    <Link href={`/repos/${repo.forge}/${repo.owner}/${repo.name}`}>
                      {repo.owner}/{repo.name}
                    </Link>
                  </h3>
                  <div className="repo-meta">
                    <span className="badge">{repo.forge}</span>
                    <StarsBadge stars={repo.stars} />
                    <span className="badge">
                      {displayLicense(event.spdx_id, event.matched_license)}
                    </span>
                    {" · "}
                    {new Date(event.committed_at).toLocaleString()}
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
              page={recent.page}
              totalPages={pages}
              hrefBase="/"
            />
          </>
        ) : (
          <p className="empty">No recent changes yet.</p>
        )}
      </section>
    </>
  );
}
