import type { Repo } from "./api";

export type SearchResult = {
  repos: Repo[];
  total: number;
  page: number;
};

export async function searchReposClient(params: {
  q?: string;
  spdx?: string;
  forge?: string;
  page?: number;
}): Promise<SearchResult> {
  const qs = new URLSearchParams();
  if (params.q) qs.set("q", params.q);
  if (params.spdx) qs.set("spdx", params.spdx);
  if (params.forge) qs.set("forge", params.forge);
  if (params.page && params.page > 1) qs.set("page", String(params.page));

  const query = qs.toString();
  const url = apiPath(`/api/v1/repos${query ? `?${query}` : ""}`);
  const res = await fetch(url, {
    headers: {
      Accept: "application/json",
    },
  });
  if (!res.ok) throw new Error(`API error ${res.status}`);

  const data = await res.json();
  return {
    repos: data.repos ?? [],
    total: data.total ?? 0,
    page: data.page > 0 ? data.page : 1,
  };
}

export const PAGE_SIZE = 20;

export function totalPages(total: number): number {
  return Math.max(1, Math.ceil(total / PAGE_SIZE));
}

function apiPath(path: string): string {
  const configured = process.env.NEXT_PUBLIC_API_URL?.replace(/\/$/, "");
  if (configured) return `${configured}${path}`;
  return path;
}
