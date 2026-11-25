"use client";

import Link from "next/link";
import { useId, useState } from "react";
import type { LicenseCount, MonthCount } from "@/lib/api";

// Categorical palette tuned for the near-black terminal background. First slot
// is the brand green (the biggest slice / MIT).
const CAT = [
  "#00e676",
  "#22d3ee",
  "#60a5fa",
  "#a78bfa",
  "#f472b6",
  "#fb923c",
  "#ffb300",
  "#facc15",
  "#4ade80",
  "#2dd4bf",
  "#f87171",
  "#94a3b8",
];

const MONTHS = [
  "Jan", "Feb", "Mar", "Apr", "May", "Jun",
  "Jul", "Aug", "Sep", "Oct", "Nov", "Dec",
];

function fmt(n: number): string {
  return n.toLocaleString("en-US");
}

// "2024-01" -> { mon: "Jan", year: "2024", m: 1 }
function parseMonth(ym: string) {
  const [y, m] = ym.split("-");
  const idx = Math.max(0, Math.min(11, parseInt(m, 10) - 1));
  return { mon: MONTHS[idx], year: y, m: idx + 1 };
}

type Toggle<T extends string> = {
  value: T;
  onChange: (v: T) => void;
  options: { value: T; label: string }[];
};

function ChartToggle<T extends string>({ value, onChange, options }: Toggle<T>) {
  return (
    <div className="chart-toggle" role="group" aria-label="Chart type">
      {options.map((o) => (
        <button
          key={o.value}
          type="button"
          aria-pressed={value === o.value}
          onClick={() => onChange(o.value)}
        >
          {o.label}
        </button>
      ))}
    </div>
  );
}

/* ------------------------------ Top licenses ------------------------------ */

export function TopLicensesChart({
  title,
  subtitle,
  data,
}: {
  title: string;
  subtitle: string;
  data: LicenseCount[];
}) {
  const [mode, setMode] = useState<"bars" | "pie">("bars");

  return (
    <section className="chart-block">
      <div className="chart-head">
        <div>
          <h2>{title}</h2>
          <p className="section-subtitle">{subtitle}</p>
        </div>
        <ChartToggle
          value={mode}
          onChange={setMode}
          options={[
            { value: "bars", label: "Bars" },
            { value: "pie", label: "Pie" },
          ]}
        />
      </div>
      {data.length === 0 ? (
        <p className="empty">No license data yet.</p>
      ) : mode === "bars" ? (
        <LicenseBars data={data} />
      ) : (
        <LicensePie data={data} />
      )}
    </section>
  );
}

function LicenseBars({ data }: { data: LicenseCount[] }) {
  const max = Math.max(1, ...data.map((l) => l.count));
  return (
    <div className="bar-chart">
      {data.map((l, i) => (
        <Link
          key={l.spdx}
          href={`/licenses/${encodeURIComponent(l.spdx)}`}
          className="bar-row"
        >
          <span className="bar-label">{l.spdx}</span>
          <span className="bar-track">
            <span
              className="bar-fill"
              style={{
                width: `${(l.count / max) * 100}%`,
                background: CAT[i % CAT.length],
              }}
            />
          </span>
          <span className="bar-value">{fmt(l.count)}</span>
        </Link>
      ))}
    </div>
  );
}

function LicensePie({ data }: { data: LicenseCount[] }) {
  const total = data.reduce((s, l) => s + l.count, 0) || 1;
  const cx = 90;
  const cy = 90;
  const r = 82;
  const rInner = 48;

  let angle = -Math.PI / 2; // start at top
  const slices = data.map((l, i) => {
    const frac = l.count / total;
    const start = angle;
    const end = angle + frac * Math.PI * 2;
    angle = end;
    const point = (a: number, rad: number) =>
      `${cx + rad * Math.cos(a)},${cy + rad * Math.sin(a)}`;
    const large = end - start > Math.PI ? 1 : 0;
    const d = [
      `M ${point(start, r)}`,
      `A ${r} ${r} 0 ${large} 1 ${point(end, r)}`,
      `L ${point(end, rInner)}`,
      `A ${rInner} ${rInner} 0 ${large} 0 ${point(start, rInner)}`,
      "Z",
    ].join(" ");
    return { d, color: CAT[i % CAT.length], frac, ...l };
  });

  return (
    <div className="pie-wrap">
      <svg
        className="pie-svg"
        viewBox="0 0 180 180"
        role="img"
        aria-label="Top licenses as a share of the displayed set"
      >
        {slices.map((s) => (
          <path key={s.spdx} d={s.d} fill={s.color}>
            <title>
              {s.spdx}: {fmt(s.count)} ({(s.frac * 100).toFixed(1)}%)
            </title>
          </path>
        ))}
      </svg>
      <ul className="pie-legend">
        {slices.map((s) => (
          <li key={s.spdx}>
            <span className="swatch" style={{ background: s.color }} />
            <Link href={`/licenses/${encodeURIComponent(s.spdx)}`}>
              {s.spdx}
            </Link>
            <span className="pie-pct">{(s.frac * 100).toFixed(1)}%</span>
            <span className="pie-count">{fmt(s.count)}</span>
          </li>
        ))}
      </ul>
    </div>
  );
}

/* --------------------------- Transitions / time --------------------------- */

export function TransitionsChart({
  title,
  subtitle,
  data,
}: {
  title: string;
  subtitle: string;
  data: MonthCount[];
}) {
  const [mode, setMode] = useState<"bars" | "line">("bars");

  return (
    <section className="chart-block">
      <div className="chart-head">
        <div>
          <h2>{title}</h2>
          <p className="section-subtitle">{subtitle}</p>
        </div>
        <ChartToggle
          value={mode}
          onChange={setMode}
          options={[
            { value: "bars", label: "Bars" },
            { value: "line", label: "Line" },
          ]}
        />
      </div>
      {data.length === 0 ? (
        <p className="empty">No transitions recorded yet.</p>
      ) : mode === "bars" ? (
        <TransitionBars data={data} />
      ) : (
        <TransitionLine data={data} />
      )}
    </section>
  );
}

function TransitionBars({ data }: { data: MonthCount[] }) {
  const max = Math.max(1, ...data.map((m) => m.count));
  return (
    <div
      className="col-chart"
      role="img"
      aria-label="License transitions per month"
    >
      {data.map((m, i) => {
        const cur = parseMonth(m.month);
        const prev = i > 0 ? parseMonth(data[i - 1].month) : null;
        const yearBoundary = prev && prev.year !== cur.year;
        return (
          <div className="col-group" key={m.month}>
            {yearBoundary && (
              <div className="year-sep" aria-hidden="true">
                <span className="year-sep-line" />
                <span className="year-sep-label">{cur.year}</span>
              </div>
            )}
            <div className="col" title={`${m.month}: ${m.count}`}>
              <span className="col-count">{m.count}</span>
              <span
                className="col-bar"
                style={{ height: `${(m.count / max) * 100}%` }}
              />
              <span className="col-label">{cur.mon}</span>
            </div>
          </div>
        );
      })}
    </div>
  );
}

function TransitionLine({ data }: { data: MonthCount[] }) {
  const gid = useId();
  const W = 1000;
  const H = 240;
  const padL = 12;
  const padR = 12;
  const padT = 26;
  const padB = 30;
  const plotW = W - padL - padR;
  const plotH = H - padT - padB;
  const n = data.length;
  const max = Math.max(1, ...data.map((m) => m.count));

  const x = (i: number) => padL + (n === 1 ? plotW / 2 : (i * plotW) / (n - 1));
  const y = (v: number) => padT + (1 - v / max) * plotH;

  const points = data.map((m, i) => ({ px: x(i), py: y(m.count), ...m }));
  const line = points.map((p) => `${p.px},${p.py}`).join(" ");
  const area = `M ${padL},${padT + plotH} L ${line
    .split(" ")
    .join(" L ")} L ${padL + plotW},${padT + plotH} Z`;

  const yearSeps = data
    .map((m, i) => {
      if (i === 0) return null;
      const cur = parseMonth(m.month);
      const prev = parseMonth(data[i - 1].month);
      if (cur.year === prev.year) return null;
      return { xpos: (x(i) + x(i - 1)) / 2, year: cur.year };
    })
    .filter(Boolean) as { xpos: number; year: string }[];

  return (
    <svg
      className="line-svg"
      viewBox={`0 0 ${W} ${H}`}
      preserveAspectRatio="xMidYMid meet"
      role="img"
      aria-label="License transitions per month, line chart"
    >
      <defs>
        <linearGradient id={`fill-${gid}`} x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stopColor="#00e676" stopOpacity="0.28" />
          <stop offset="100%" stopColor="#00e676" stopOpacity="0" />
        </linearGradient>
      </defs>

      {/* baseline */}
      <line
        x1={padL}
        y1={padT + plotH}
        x2={padL + plotW}
        y2={padT + plotH}
        className="line-axis"
      />

      {/* year separators */}
      {yearSeps.map((s) => (
        <g key={s.year}>
          <line
            x1={s.xpos}
            y1={padT - 6}
            x2={s.xpos}
            y2={padT + plotH}
            className="year-sep-svg"
          />
          <text x={s.xpos} y={padT - 10} className="year-sep-text">
            {s.year}
          </text>
        </g>
      ))}

      <path d={area} fill={`url(#fill-${gid})`} />
      <polyline points={line} className="line-path" />

      {points.map((p) => {
        const label = parseMonth(p.month);
        return (
          <g key={p.month}>
            <circle cx={p.px} cy={p.py} r={3} className="line-dot">
              <title>
                {p.month}: {p.count}
              </title>
            </circle>
            <text x={p.px} y={H - 10} className="line-xlabel">
              {label.mon}
            </text>
          </g>
        );
      })}
    </svg>
  );
}
