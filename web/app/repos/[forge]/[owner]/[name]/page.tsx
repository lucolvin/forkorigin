import Link from "next/link";
import { displayLicense, forgeUrl, formatDate, getTimeline } from "@/lib/api";
import { getPreviousLicenses } from "@/lib/license-utils";
import { RepoTimeline } from "@/components/RepoTimeline";
import { StarsBadge } from "@/components/StarsBadge";
import { notFound } from "next/navigation";

export const dynamic = "force-dynamic";

export default async function RepoPage({
  params,
}: {
  params: { forge: string; owner: string; name: string };
}) {
  let data;
  try {
    data = await getTimeline(params.forge, params.owner, params.name);
  } catch {
    notFound();
  }

  const { repo, events, availability } = data;
  const currentLicense = displayLicense(
    repo.current_spdx ?? "",
    repo.current_license
  );
  const previousLicenses = getPreviousLicenses(events);

  return (
    <>
      <section className="page-header">
        <p className="repo-meta">
          <span className="badge">{repo.forge}</span>
          <StarsBadge stars={repo.stars} />
          {" · "}
          <a
            className="repo-gh"
            href={forgeUrl(repo)}
            target="_blank"
            rel="noopener noreferrer"
          >
            View on {repo.forge} ↗
          </a>
        </p>
        <h1>
          {repo.owner}/{repo.name}
        </h1>

        <div className="license-summary">
          {currentLicense !== "Unknown license" ? (
            <p className="license-current">
              Current license:{" "}
              <span className="badge badge--current">{currentLicense}</span>
              {repo.current_license &&
                repo.current_license !== repo.current_spdx &&
                repo.current_license !== currentLicense && (
                  <span className="license-detail"> ({repo.current_license})</span>
                )}
            </p>
          ) : null}

          {previousLicenses.length > 0 && (
            <p className="license-previous">
              Previously:{" "}
              {previousLicenses.map((license) => (
                <span key={license} className="badge badge--previous">
                  {license}
                </span>
              ))}
            </p>
          )}
        </div>

        {repo.removed_at && (
          <p className="repo-removed-note">
            This repository is no longer public — removed{" "}
            {formatDate(repo.removed_at)} (deleted, renamed, or made private). Its
            license history is kept here for reference.
          </p>
        )}

        {repo.last_scanned_at && (
          <p className="repo-meta">
            Last scanned {formatDate(repo.last_scanned_at)}
          </p>
        )}
      </section>

      <section>
        <h2>License timeline</h2>
        <RepoTimeline events={events} availability={availability} />
      </section>

      <p>
        <Link href="/">← Back to search</Link>
      </p>
    </>
  );
}
