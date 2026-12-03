import type { AvailabilityEvent, LicenseEvent } from "@/lib/api";
import { formatDate } from "@/lib/api";
import { isLicenseTransition, licenseLabel } from "@/lib/license-utils";

type RepoTimelineProps = {
  events: LicenseEvent[];
  availability?: AvailabilityEvent[];
};

// A removal (deleted / renamed / made private) and a restoration are shown as
// distinct markers interleaved by date with the git license events.
function AvailabilityRow({ event }: { event: AvailabilityEvent }) {
  const removed = event.status === "removed";
  return (
    <div className={`commit commit--avail ${removed ? "commit--removed" : "commit--restored"}`}>
      <div className="commit-line">
        <span className="commit-date">{formatDate(event.observed_at)}</span>
        <span className="commit-flag">{removed ? "REMOVED" : "RESTORED"}</span>
      </div>
      <div className="commit-msg">
        <span className="lic">
          {removed
            ? "Repository no longer public — deleted, renamed, or made private"
            : "Repository public again"}
        </span>
      </div>
    </div>
  );
}

function EventRow({
  event,
  events,
  index,
}: {
  event: LicenseEvent;
  events: LicenseEvent[];
  index: number;
}) {
  const label = licenseLabel(event);
  const transition = isLicenseTransition(events, index);
  const changed = transition.changed && transition.from && transition.to;
  const diff = event.diff ?? [];
  const added = diff.filter((l) => l.op === "+").length;
  const removed = diff.filter((l) => l.op === "-").length;

  return (
    <div className={`commit ${changed ? "commit--change" : ""}`}>
      <div className="commit-line">
        <span className="commit-sha">
          {event.commit_url ? (
            <a href={event.commit_url} target="_blank" rel="noopener noreferrer">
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
          event.matched_license !== label && <span>{event.matched_license}</span>}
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
                {line.op === " " ? " " : line.op} {line.text || " "}
                {"\n"}
              </span>
            ))}
          </pre>
        </details>
      )}
    </div>
  );
}

export function RepoTimeline({ events, availability = [] }: RepoTimelineProps) {
  if (events.length === 0 && availability.length === 0) {
    return <p className="empty">No license changes recorded yet.</p>;
  }

  // Merge the two streams newest-first: license events keyed by commit date,
  // availability markers by when the change was observed.
  type Item =
    | { kind: "event"; date: string; event: LicenseEvent; index: number }
    | { kind: "avail"; date: string; event: AvailabilityEvent };

  const items: Item[] = [
    ...events.map((event, index) => ({
      kind: "event" as const,
      date: event.committed_at,
      event,
      index,
    })),
    ...availability.map((event) => ({
      kind: "avail" as const,
      date: event.observed_at,
      event,
    })),
  ].sort((a, b) => new Date(b.date).getTime() - new Date(a.date).getTime());

  return (
    <div className="log">
      <div className="log-head">
        license history (git log --follow LICENSE) · {events.length} event
        {events.length === 1 ? "" : "s"}
      </div>

      {items.map((item) =>
        item.kind === "avail" ? (
          <AvailabilityRow key={item.event.id} event={item.event} />
        ) : (
          <EventRow
            key={item.event.id}
            event={item.event}
            events={events}
            index={item.index}
          />
        )
      )}
    </div>
  );
}
