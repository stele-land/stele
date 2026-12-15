import { REPO, gnoweb } from "@/lib/site";

function Mark() {
  return (
    <svg width="16" height="20" viewBox="0 0 16 20" aria-hidden="true">
      <path d="M1 19.5V8a7 7 0 0 1 14 0v11.5Z" fill="currentColor" />
      <path d="M4.5 11h7M4.5 14h7" stroke="#000" strokeWidth="1.4" />
    </svg>
  );
}

export function SiteNav() {
  return (
    <header className="nav">
      <div className="wrap nav-in">
        <a className="brand" href="/">
          <Mark />
          Stele
        </a>
        <nav aria-label="Main">
          <a href="/feed">Feed</a>
          <a href="/watchlists">Watchlists</a>
          <a href="/witnesses">Witnesses</a>
          <a href="/verify">Verify</a>
          <a className="nav-gno" href={gnoweb()}>
            Built on gno.land
          </a>
        </nav>
      </div>
    </header>
  );
}

export function SiteFooter() {
  return (
    <footer className="wrap footer">
      <p className="wordmark" aria-hidden="true">
        STELE
      </p>
      <div className="footer-row">
        <span>Public memory for what gets deleted. Built on gno.land, written in Gno.</span>
        <nav aria-label="Footer">
          <a href="/witnesses#join">Become a witness</a>
          <a href={gnoweb()}>Realm</a>
          <a href={REPO}>Source</a>
        </nav>
      </div>
    </footer>
  );
}

export function GnowebLink({ path, label = "View on gnoweb" }: { path?: string; label?: string }) {
  return (
    <a className="gnoweb-link" href={gnoweb(path)}>
      <span aria-hidden="true">↗</span>
      {label}
    </a>
  );
}

export function DemoNote({ children }: { children: React.ReactNode }) {
  return (
    <p className="demo-note">
      <span>Demo</span>
      {children}
    </p>
  );
}
