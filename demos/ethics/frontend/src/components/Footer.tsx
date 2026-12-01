/** The brand footer: the usual company links, the Speak-Up helpline, and the fictional company line. */
import { startHelplineCall } from "../voice/call";
import { Link } from "react-router-dom";
import { Logo } from "./Logo";

const COLUMNS: { title: string; links: { label: string; to: string }[] }[] = [
  {
    title: "Shop",
    links: [
      { label: "Shirts", to: "/" },
      { label: "Suits and blazers", to: "/" },
      { label: "Trousers and denim", to: "/" },
      { label: "Ethnic wear", to: "/" },
    ],
  },
  {
    title: "Help",
    links: [
      { label: "Contact us", to: "/" },
      { label: "Track an order", to: "/" },
      { label: "Returns and exchanges", to: "/" },
      { label: "Find a store", to: "/" },
    ],
  },
  {
    title: "Company",
    links: [
      { label: "About Sutrava", to: "/" },
      { label: "Careers", to: "/" },
      { label: "Investors", to: "/" },
      { label: "Press", to: "/" },
    ],
  },
  {
    title: "Policies",
    links: [
      { label: "Privacy policy", to: "/" },
      { label: "Terms of use", to: "/" },
      { label: "Grievance officer", to: "/" },
      { label: "Whistleblower policy", to: "/" },
    ],
  },
];

export function Footer() {
  return (
    <footer className="site-footer">
      <div className="site-footer-in">
        <div className="footer-brand">
          <Logo size={26} />
          <p>Menswear made in Bengaluru and Tiruppur since 1994.</p>
          <Link
            to="/speak-up"
            className="footer-speak"
            onClick={(e) => {
              e.preventDefault();
              startHelplineCall();
            }}
          >
            Ethics &amp; Speak-Up Helpline
          </Link>
          <p className="footer-speak-note">Confidential, 24x7, English and Hindi. You can stay anonymous.</p>
        </div>
        {COLUMNS.map((c) => (
          <nav key={c.title} className="footer-col" aria-label={c.title}>
            <h2>{c.title}</h2>
            <ul>
              {c.links.map((l) => (
                <li key={l.label}>
                  <Link to={l.to}>{l.label}</Link>
                </li>
              ))}
            </ul>
          </nav>
        ))}
      </div>
      <div className="footer-legal">
        <p>
          © 2026 Sutrava Apparel Ltd. CIN L18101KA1994PLC016472. Registered office: Sutrava House, 42 Old Airport Road, Bengaluru 560017.
        </p>
        <p>
          Sutrava is a fictional company in a Voqalize demo. <Link to="/cases">Ethics Office console</Link>
        </p>
      </div>
    </footer>
  );
}
