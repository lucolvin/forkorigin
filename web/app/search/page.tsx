import Link from "next/link";
import { RepoSearch } from "@/components/RepoSearch";

export const dynamic = "force-dynamic";

export default function SearchPage() {
  return (
    <>
      <section className="page-header">
        <h1>Search all sources</h1>
        <p className="repo-meta">
          Search and paginate across all indexed repositories and licenses.
        </p>
      </section>

      <RepoSearch browseAll title="All repositories" />

      <p style={{ marginTop: "2rem" }}>
        <Link href="/">← Back to overview</Link>
      </p>
    </>
  );
}
