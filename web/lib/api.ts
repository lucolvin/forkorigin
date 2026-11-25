const API_URL =
  process.env.API_URL ||
  process.env.NEXT_PUBLIC_API_URL ||
  "http://localhost:8080";

export type Repo = {
  id: string;
  forge: string;
  owner: string;
  name: string;
  clone_url: string;
  default_branch: string;
  last_scanned_at?: string;
  scan_status: string;
  current_spdx?: string;
  current_license?: string;
  stars?: number;
};

export type LicenseEvent = {
  id: string;
  repo_id: string;
  commit_sha: string;
  committed_at: string;
  author_name: string;
  license_path: string;
  content_sha256: string;
  spdx_id: string;
  confidence: number;
  matched_license: string;
  is_rename: boolean;
  commit_url?: string;
};

export type Stats = {
  repo_count: number;
  license_event_count: number;
  recent_changes: number;
};

async function fetchJSON<T>(path: string): Promise<T> {
  const res = await fetch(`${API_URL}${path}`, { next: { revalidate: 60 } });
  if (!res.ok) {
    throw new Error(`API error ${res.status}`);
  }
  return res.json();
}

export function searchRepos(params: {
  q?: string;
  spdx?: string;
  forge?: string;
  page?: number;
}) {
  const qs = new URLSearchParams();
  if (params.q) qs.set("q", params.q);
  if (params.spdx) qs.set("spdx", params.spdx);
  if (params.forge) qs.set("forge", params.forge);
  if (params.page) qs.set("page", String(params.page));
  const query = qs.toString();
  return fetchJSON<{ repos: Repo[]; total: number; page: number }>(
    `/api/v1/repos${query ? `?${query}` : ""}`
  );
}

export function getRepo(forge: string, owner: string, name: string) {
  return fetchJSON<{ repo: Repo }>(`/api/v1/repos/${forge}/${owner}/${name}`);
}

export function getTimeline(forge: string, owner: string, name: string) {
  return fetchJSON<{ repo: Repo; events: LicenseEvent[] }>(
    `/api/v1/repos/${forge}/${owner}/${name}/timeline`
  );
}

export function getStats() {
  return fetchJSON<Stats>("/api/v1/stats");
}

export function getRecent(limit = 20, page = 1) {
  const qs = new URLSearchParams({
    limit: String(limit),
    page: String(page),
  });
  return fetchJSON<{
    items: { event: LicenseEvent; repo: Repo }[];
    total: number;
    page: number;
    limit: number;
  }>(`/api/v1/recent?${qs}`);
}

export function repoPath(repo: Repo) {
  return `/repos/${repo.forge}/${repo.owner}/${repo.name}`;
}

/** Canonical web URL for a repo on its forge (GitHub, GitLab, …). */
export function forgeUrl(repo: {
  forge: string;
  owner: string;
  name: string;
  clone_url?: string;
}): string {
  if (repo.clone_url) {
    return repo.clone_url.replace(/\.git$/, "");
  }
  const host =
    repo.forge === "gitlab"
      ? "gitlab.com"
      : repo.forge === "bitbucket"
        ? "bitbucket.org"
        : "github.com";
  return `https://${host}/${repo.owner}/${repo.name}`;
}

export function displayLicense(spdx: string, matched?: string) {
  if (spdx && spdx !== "NOASSERTION") return spdx;
  if (matched && matched !== "NOASSERTION") return matched;
  return "Unknown license";
}

export function formatDate(iso: string) {
  return new Date(iso).toLocaleDateString("en-US", {
    year: "numeric",
    month: "short",
    day: "numeric",
  });
}

export function formatStarCount(stars?: number | null): string | null {
  if (stars == null || stars < 0) return null;
  if (stars >= 1_000_000) {
    const value = stars / 1_000_000;
    return `${value >= 10 ? Math.round(value) : value.toFixed(1).replace(/\.0$/, "")}M`;
  }
  if (stars >= 10_000) return `${Math.round(stars / 1_000)}k`;
  if (stars >= 1_000) {
    const value = stars / 1_000;
    return `${value.toFixed(1).replace(/\.0$/, "")}k`;
  }
  return stars.toLocaleString();
}
