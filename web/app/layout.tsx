import "./globals.css";
import type { Metadata } from "next";
import Link from "next/link";

export const metadata: Metadata = {
  title: "forkorigin — OSS License History",
  description: "Track and search open-source license changes over time",
};

export default function RootLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return (
    <html lang="en">
      <body>
        <header className="site-header">
          <div className="container header-inner">
            <Link href="/" className="logo">
              forkorigin
            </Link>
            <nav>
              <Link href="/search">Search</Link>
              <Link href="/licenses/MIT">MIT</Link>
              <Link href="/licenses/Apache-2.0">Apache-2.0</Link>
              <Link href="/licenses/GPL-3.0">GPL-3.0</Link>
            </nav>
          </div>
        </header>
        <main className="container">{children}</main>
        <footer className="site-footer">
          <div className="container">
            <p>
              Open-source license history directory —{" "}
              <a href="https://forkorigin.dev">forkorigin.dev</a>
            </p>
          </div>
        </footer>
      </body>
    </html>
  );
}
