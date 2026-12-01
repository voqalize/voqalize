/**
 * The brand's thin header, on every route. Shop and Stores are not built in
 * this demo and go to the contact page. Speak up is Speak up now: it opens the
 * intake room and starts the call in the same click (`startHelplineCall`;
 * `nav:speakup`, the brain's `site.go` rings it).
 */
import { NavLink, useLocation } from "react-router-dom";
import { startHelplineCall } from "../voice/call";
import { Logo } from "./Logo";

const LINKS: { label: string; to: string; thing?: string; end?: boolean }[] = [
  { label: "Shop", to: "/" },
  { label: "Stores", to: "/" },
  { label: "Contact", to: "/", thing: "nav:contact", end: true },
  { label: "Speak up", to: "/speak-up", thing: "nav:speakup" },
];

export function Header() {
  const path = useLocation().pathname;
  const room = path.startsWith("/speak-up");
  const console = path.startsWith("/cases");
  return (
    <header className={`site-header${room ? " is-room" : ""}${console ? " is-console" : ""}`}>
      <a className="skip-link" href="#main">
        Skip to content
      </a>
      <div className="site-header-in">
        <NavLink to="/" className="brand-link" aria-label="Sutrava, contact us">
          <Logo />
        </NavLink>
        {console ? <span className="header-tag">Ethics Office</span> : null}
        <nav className="site-nav" aria-label="Main">
          {LINKS.map((l) => (
            <NavLink
              key={l.label}
              to={l.to}
              end={l.end}
              data-stage-thing={l.thing}
              onClick={
                l.thing === "nav:speakup"
                  ? (e) => {
                      e.preventDefault();
                      startHelplineCall();
                    }
                  : undefined
              }
              className={({ isActive }) =>
                `site-nav-link${l.thing === "nav:speakup" ? " is-speak" : ""}${isActive && l.thing && !(l.thing === "nav:contact" && path !== "/") ? " is-active" : ""}`
              }
            >
              {l.label}
            </NavLink>
          ))}
        </nav>
      </div>
    </header>
  );
}
