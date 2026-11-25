"use client";

import Link from "next/link";
import { useState } from "react";
import type { LicenseEvent, Repo } from "@/lib/api";
import { forgeUrl } from "@/lib/api";
import { RepoSearch } from "./RepoSearch";
import { StarsBadge } from "./StarsBadge";

type HomeDirectoryProps = {
  recent: { event: LicenseEvent; repo: Repo }[];
};

export function HomeDirectory({ recent }: HomeDirectoryProps) {
  const [searchActive, setSearchActive] = useState(false);
  const hasRecent = recent.length > 0;

  return (
    <>
      <RepoSearch browseAll onActiveChange={setSearchActive} />

      {!searchActive && hasRecent && (
        <section className="home-recent">
          <h2>Recent license changes</h2>
          <ul className="repo-list">
            {recent.map(({ repo, event }) => (
              <li key={event.id} className="repo-item">
                <h3>
                  <Link href={`/repos/${repo.forge}/${repo.owner}/${repo.name}`}>
                    {repo.owner}/{repo.name}
                  </Link>
                </h3>
                <div className="repo-meta">
                  <StarsBadge stars={repo.stars} />
                  <span className="badge">{event.spdx_id}</span>
                  {" · "}
                  {new Date(event.committed_at).toLocaleDateString()}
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
        </section>
      )}

      {!searchActive && !hasRecent && (
        <p className="empty">
          No indexed repositories yet. The scheduler is indexing the seed list.
        </p>
      )}
    </>
  );
}
