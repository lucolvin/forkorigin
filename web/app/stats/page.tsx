import type { Metadata } from "next";
import { getMetrics, type Metrics } from "@/lib/api";
import { TopLicensesChart, TransitionsChart } from "@/components/StatsCharts";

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

export default async function StatsPage() {
  const metrics = await getMetrics().catch(() => EMPTY);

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

      <TopLicensesChart
        title="Top licenses"
        subtitle="Most common current license across all indexed repositories."
        data={metrics.top_licenses}
      />

      <TransitionsChart
        title="License transitions over time"
        subtitle="Commits where a project changed its declared license, by month (last 24 months, future-dated commits excluded)."
        data={metrics.transitions_by_month}
      />
    </>
  );
}
