import type { LicenseEvent } from "@/lib/api";
import { displayLicense, formatDate } from "@/lib/api";
import {
  isLicenseTransition,
  licenseLabel,
} from "@/lib/license-utils";

type RepoTimelineProps = {
  events: LicenseEvent[];
};

export function RepoTimeline({ events }: RepoTimelineProps) {
  if (events.length === 0) {
    return <p className="empty">No license changes recorded yet.</p>;
  }

  return (
    <div className="timeline">
      {events.map((event, index) => {
        const label = licenseLabel(event);
        const transition = isLicenseTransition(events, index);

        return (
          <div
            key={event.id}
            className={`timeline-item ${transition.changed ? "timeline-item--change" : ""}`}
          >
            <div className="timeline-rail" aria-hidden="true">
              <span className="timeline-dot" />
            </div>

            <div className="timeline-content">
              {transition.changed && transition.from && transition.to && (
                <div className="license-change-flag">
                  License changed: {transition.from} → {transition.to}
                </div>
              )}

              <div className="timeline-date">{formatDate(event.committed_at)}</div>
              <div className="timeline-license">{label}</div>
              <div className="repo-meta">
                {event.matched_license &&
                  event.matched_license !== event.spdx_id &&
                  event.matched_license !== label && (
                    <span>{event.matched_license} · </span>
                  )}
                <code>{event.license_path}</code>
                {event.is_rename && " · renamed"}
                {event.commit_url && (
                  <>
                    {" · "}
                    <a
                      href={event.commit_url}
                      target="_blank"
                      rel="noopener noreferrer"
                    >
                      {event.commit_sha.slice(0, 7)}
                    </a>
                  </>
                )}
              </div>
            </div>
          </div>
        );
      })}
    </div>
  );
}
