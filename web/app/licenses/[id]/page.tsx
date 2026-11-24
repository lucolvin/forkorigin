import Link from "next/link";
import { RepoSearch } from "@/components/RepoSearch";

export const dynamic = "force-dynamic";

export default function LicenseBrowsePage({
  params,
}: {
  params: { id: string };
}) {
  const spdx = decodeURIComponent(params.id);

  return (
    <>
      <section className="page-header">
        <h1>Repositories licensed under {spdx}</h1>
        <p className="repo-meta">Search and browse indexed projects</p>
      </section>

      <RepoSearch initialSpdx={spdx} title={`${spdx} repositories`} />

      <p style={{ marginTop: "2rem" }}>
        <Link href="/">← Back to search</Link>
      </p>
    </>
  );
}
