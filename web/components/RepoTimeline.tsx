import type { LicenseEvent } from "@/lib/api";
import { formatDate } from "@/lib/api";
import { isLicenseTransition, licenseLabel } from "@/lib/license-utils";

type RepoTimelineProps = {
  events: LicenseEvent[];
};

export function RepoTimeline({ events }: RepoTimelineProps) {
  if (events.length === 0) {
    return <p className="empty">No license changes recorded yet.</p>;
  }

  return (
    <div className="log">
      <div className="log-head">
        license history (git log --follow LICENSE) · {events.length} event
        {events.length === 1 ? "" : "s"}
      </div>

      {events.map((event, index) => {
        const label = licenseLabel(event);
        const transition = isLicenseTransition(events, index);
        const changed = transition.changed && transition.from && transition.to;
        const diff = event.diff ?? [];
        const added = diff.filter((l) => l.op === "+").length;
        const removed = diff.filter((l) => l.op === "-").length;

        return (
          <div
            key={event.id}
            className={`commit ${changed ? "commit--change" : ""}`}
          >
            <div className="commit-line">
              <span className="commit-sha">
                {event.commit_url ? (
                  <a
                    href={event.commit_url}
                    target="_blank"
                    rel="noopener noreferrer"
                  >
                    {event.commit_sha.slice(0, 7)}
                  </a>
                ) : (
                  event.commit_sha.slice(0, 7)
                )}
              </span>
              <span className="commit-date">{formatDate(event.committed_at)}</span>
              {changed && <span className="commit-flag">CHANGED</span>}
            </div>

            <div className="commit-msg">
              {changed ? (
                <>
                  <span className="minus">- {transition.from}</span>
                  {"  "}
                  <span className="plus">+ {transition.to}</span>
                </>
              ) : (
                <span className="lic">{label}</span>
              )}
            </div>

            <div className="commit-sub">
              {event.matched_license &&
                event.matched_license !== event.spdx_id &&
                event.matched_license !== label && (
                  <span>{event.matched_license}</span>
                )}
              {event.file_url ? (
                <a
                  href={event.file_url}
                  target="_blank"
                  rel="noopener noreferrer"
                  title="View this license file at this commit"
                >
                  <code>{event.license_path}</code>
                </a>
              ) : (
                <code>{event.license_path}</code>
              )}
              {event.is_rename && <span>· renamed</span>}
            </div>

            {diff.length > 0 && (
              <details className="diff">
                <summary>
                  diff vs previous
                  <span className="diff-stat diff-stat-add">+{added}</span>
                  <span className="diff-stat diff-stat-del">-{removed}</span>
                </summary>
                <pre className="diff-body">
                  {diff.map((line, k) => (
                    <span
                      key={k}
                      className={
                        line.op === "+"
                          ? "diff-line diff-add"
                          : line.op === "-"
                            ? "diff-line diff-del"
                            : "diff-line diff-ctx"
                      }
                    >
                      {line.op === " " ? " " : line.op} {line.text || " "}
                      {"\n"}
                    </span>
                  ))}
                </pre>
              </details>
            )}
          </div>
        );
      })}
    </div>
  );
}
