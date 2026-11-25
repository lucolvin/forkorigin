import Link from "next/link";
import type { Metadata } from "next";
import { getMetrics, type Metrics } from "@/lib/api";

// Render per-request (so the page is never prerendered at build time with an
// unreachable API, which would bake in empty charts). The expensive metrics
// query itself is still cached for 5 minutes at the fetch layer (getMetrics),
// so this does not hit the DB on every request.
export const dynamic = "force-dynamic";

export const metadata: Metadata = {
  title: "Stats: forkorigin",
  description: "Metrics and charts for the open-source license history corpus",
};

const EMPTY: Metrics = {
  repo_count: 0,
  scanned_count: 0,
  license_event_count: 0,
  transition_count: 0,
  top_licenses: [],
  transitions_by_month: [],
};

function fmt(n: number): string {
  return n.toLocaleString("en-US");
}

// "2024-01" -> { label: "Jan", year: "2024" | null (only on January) }
function monthLabel(ym: string): { label: string; year: string | null } {
  const [y, m] = ym.split("-");
  const names = [
    "Jan", "Feb", "Mar", "Apr", "May", "Jun",
    "Jul", "Aug", "Sep", "Oct", "Nov", "Dec",
  ];
  const idx = Math.max(0, Math.min(11, parseInt(m, 10) - 1));
  return { label: names[idx], year: idx === 0 ? y : null };
}

export default async function StatsPage() {
  const metrics = await getMetrics().catch(() => EMPTY);

  const maxLicense = Math.max(1, ...metrics.top_licenses.map((l) => l.count));
  const maxMonth = Math.max(
    1,
    ...metrics.transitions_by_month.map((m) => m.count)
  );

  return (
    <>
      <section className="hero hero--compact">
        <div className="hero-path">
          ~/ <span className="accent">forkorigin</span> ${" "}
          <span style={{ color: "var(--muted)" }}>stats --all</span>
        </div>
        <h1>Corpus metrics</h1>
        <p>
          A live look at every project forkorigin has indexed and the license
          transitions found across them.
        </p>
      </section>

      <section className="stats-row stats-row--four">
        <div className="stat-card">
          <div className="value">{fmt(metrics.repo_count)}</div>
          <div className="label">Repositories</div>
        </div>
        <div className="stat-card">
          <div className="value">{fmt(metrics.scanned_count)}</div>
          <div className="label">Scanned</div>
        </div>
        <div className="stat-card">
          <div className="value">{fmt(metrics.license_event_count)}</div>
          <div className="label">License events</div>
        </div>
        <div className="stat-card">
          <div className="value">{fmt(metrics.transition_count)}</div>
          <div className="label">License transitions</div>
        </div>
      </section>

      <section className="chart-block">
        <div className="section-header">
          <div>
            <h2>Top licenses</h2>
            <p className="section-subtitle">
              Most common current license across all indexed repositories.
            </p>
          </div>
        </div>
        {metrics.top_licenses.length ? (
          <div className="bar-chart">
            {metrics.top_licenses.map((l) => (
              <Link
                key={l.spdx}
                href={`/licenses/${encodeURIComponent(l.spdx)}`}
                className="bar-row"
              >
                <span className="bar-label">{l.spdx}</span>
                <span className="bar-track">
                  <span
                    className="bar-fill"
                    style={{ width: `${(l.count / maxLicense) * 100}%` }}
                  />
                </span>
                <span className="bar-value">{fmt(l.count)}</span>
              </Link>
            ))}
          </div>
        ) : (
          <p className="empty">No license data yet.</p>
        )}
      </section>

      <section className="chart-block">
        <div className="section-header">
          <div>
            <h2>License transitions over time</h2>
            <p className="section-subtitle">
              Commits where a project changed its declared license, by month
              (last 24 months, future-dated commits excluded).
            </p>
          </div>
        </div>
        {metrics.transitions_by_month.length ? (
          <div className="col-chart" role="img" aria-label="License transitions per month">
            {metrics.transitions_by_month.map((m) => {
              const { label, year } = monthLabel(m.month);
              return (
                <div className="col" key={m.month} title={`${m.month}: ${m.count}`}>
                  <span className="col-count">{m.count}</span>
                  <span
                    className="col-bar"
                    style={{ height: `${(m.count / maxMonth) * 100}%` }}
                  />
                  <span className="col-label">
                    {label}
                    {year && <span className="col-year">{year}</span>}
                  </span>
                </div>
              );
            })}
          </div>
        ) : (
          <p className="empty">No transitions recorded yet.</p>
        )}
      </section>
    </>
  );
}
