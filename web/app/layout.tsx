import "./globals.css";
import type { Metadata } from "next";
import Link from "next/link";
import Script from "next/script";
import { JetBrains_Mono } from "next/font/google";

const jetbrainsMono = JetBrains_Mono({
  subsets: ["latin"],
  variable: "--font-mono",
  display: "swap",
});

const GITHUB_URL = "https://github.com/lucolvin/forkorigin";

export const metadata: Metadata = {
  title: "forkorigin: OSS License History",
  description: "Track and search open-source license changes over time",
};

function GitHubIcon() {
  return (
    <svg viewBox="0 0 16 16" aria-hidden="true" className="gh-icon">
      <path d="M8 0C3.58 0 0 3.58 0 8c0 3.54 2.29 6.53 5.47 7.59.4.07.55-.17.55-.38 0-.19-.01-.82-.01-1.49-2.01.37-2.53-.49-2.69-.94-.09-.23-.48-.94-.82-1.13-.28-.15-.68-.52-.01-.53.63-.01 1.08.58 1.23.82.72 1.21 1.87.87 2.33.66.07-.52.28-.87.51-1.07-1.78-.2-3.64-.89-3.64-3.95 0-.87.31-1.59.82-2.15-.08-.2-.36-1.02.08-2.12 0 0 .67-.21 2.2.82.64-.18 1.32-.27 2-.27.68 0 1.36.09 2 .27 1.53-1.04 2.2-.82 2.2-.82.44 1.1.16 1.92.08 2.12.51.56.82 1.27.82 2.15 0 3.07-1.87 3.76-3.65 3.95.29.25.54.73.54 1.48 0 1.07-.01 1.93-.01 2.2 0 .21.15.46.55.38A8.01 8.01 0 0016 8c0-4.42-3.58-8-8-8z" />
    </svg>
  );
}

export default function RootLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return (
    <html lang="en" className={jetbrainsMono.variable}>
      <body>
        {/* Analytics: Umami (self-hosted). Only loads when the deploy provides
            both NEXT_PUBLIC_UMAMI_SRC and NEXT_PUBLIC_UMAMI_WEBSITE_ID, so forks
            and local builds don't phone home to our instance. */}
        {process.env.NEXT_PUBLIC_UMAMI_SRC &&
          process.env.NEXT_PUBLIC_UMAMI_WEBSITE_ID && (
            <Script
              defer
              src={process.env.NEXT_PUBLIC_UMAMI_SRC}
              data-website-id={process.env.NEXT_PUBLIC_UMAMI_WEBSITE_ID}
              strategy="afterInteractive"
            />
          )}
        <header className="site-header">
          <div className="container header-inner">
            <Link href="/" className="logo">
              <span className="logo-text">
                fork<span className="logo-accent">origin</span>
              </span>
            </Link>
            <nav className="site-nav">
              <Link href="/search">Search</Link>
              <Link href="/stats">Stats</Link>
              <Link href="/licenses/MIT">MIT</Link>
              <Link href="/licenses/Apache-2.0">Apache-2.0</Link>
              <Link href="/licenses/GPL-3.0">GPL-3.0</Link>
              <a href="/docs" className="nav-api">
                API
              </a>
              <a
                href={GITHUB_URL}
                target="_blank"
                rel="noopener noreferrer"
                className="nav-github"
                aria-label="View source on GitHub"
              >
                <GitHubIcon />
                <span>GitHub</span>
              </a>
            </nav>
          </div>
        </header>
        <main className="container">{children}</main>
        <footer className="site-footer">
          <div className="container footer-inner">
            <p>
              Open-source license history directory ·{" "}
              <a href="https://forkorigin.dev">forkorigin.dev</a>
            </p>
            <p className="footer-links">
              <a href="/docs">API docs</a>
              <span className="footer-sep" aria-hidden="true">
                ·
              </span>
              <a href={GITHUB_URL} target="_blank" rel="noopener noreferrer">
                Source on GitHub
              </a>
            </p>
          </div>
        </footer>
      </body>
    </html>
  );
}
