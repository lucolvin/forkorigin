/**
 * A terminal-styled loading indicator: a prompt line with a blinking cursor, a
 * braille spinner, and an indeterminate scanning bar. Pure CSS animation, no
 * state, so it is cheap to mount/unmount while a query is in flight.
 */
export function TerminalLoader({ label = "querying" }: { label?: string }) {
  return (
    <div className="term-loader" role="status" aria-live="polite">
      <div className="term-loader-line">
        <span className="accent">~/forkorigin</span>
        <span className="term-muted"> $ </span>
        <span>scan --licenses</span>
        <span className="term-cursor" aria-hidden="true" />
      </div>
      <div className="term-loader-status">
        <span className="term-spin" aria-hidden="true" />
        <span>{label}…</span>
      </div>
      <div className="term-bar" aria-hidden="true">
        <span className="term-bar-fill" />
      </div>
    </div>
  );
}
