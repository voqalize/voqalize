/**
 * The fictional company: profile, helpline, contact details and every unit code
 * (CONTRACT.md, "The company"). Read from `data/company.json`, which the brain
 * reads too.
 */
import raw from "../../../data/company.json";

export type UnitKind =
  | "corporate"
  | "factory"
  | "warehouse"
  | "ecom"
  | "store"
  | "franchise"
  | "vendor"
  | "jobwork"
  | "logistics"
  | "contractor"
  | "agency";

export interface Unit {
  code: string;
  kind: UnitKind;
  name: string;
  city: string;
  state: string;
  pin: string;
  region?: string;
  head_role?: string;
  address?: string;
  note?: string;
}

export interface PostalAddress {
  attention: string;
  lines: string[];
  city: string;
  state: string;
  pin: string;
}

export interface Company {
  company: {
    name: string;
    legal_name: string;
    tagline: string;
    founded: number;
    listed: string;
    hq: string;
    description: string;
    products: string[];
    factories: number;
    warehouses: number;
    stores_total: number;
    franchise_total: number;
    store_cities: number;
    employees: string;
    website: string;
    app: string;
  };
  helpline: {
    name: string;
    phone: string;
    phone_note: string;
    hours: string;
    languages: string[];
    email: string;
    web: string;
    postal: PostalAddress;
    ethics_office: string;
    audit_committee: string;
    anonymity: string;
    non_retaliation: string;
    policy: string;
  };
  contact: {
    customer_care: {
      phone: string;
      email: string;
      hours: string;
      languages: string[];
      order_help: string;
      returns: string;
      returns_window_days: number;
    };
    stores: { count_line: string; locator: string };
    corporate: { name: string; address: string[]; phone: string; email: string; hours: string };
    press: { email: string; note: string };
    careers: { email: string; note: string };
    grievance_officer: {
      title: string;
      law: string;
      name: string;
      email: string;
      address: string[];
      response: string;
    };
    company_secretary: {
      title: string;
      name: string;
      email: string;
      investors_email: string;
      address: string[];
    };
  };
  units: Unit[];
}

export const COMPANY = raw as unknown as Company;
export const UNITS: readonly Unit[] = COMPANY.units;

const BY_CODE = new Map(UNITS.map((u) => [u.code, u]));

export function unitByCode(code: string | undefined | null): Unit | undefined {
  if (!code) return undefined;
  return BY_CODE.get(code.trim().toUpperCase());
}

/** "Peenya factory · Bengaluru"; an unknown code comes back as itself. */
export function unitLabel(code: string | undefined | null): string {
  const u = unitByCode(code);
  if (!u) return code ?? "";
  return `${u.name} · ${u.city}`;
}

const KIND_LABELS: Record<UnitKind, string> = {
  corporate: "Corporate office",
  factory: "Factory",
  warehouse: "Warehouse",
  ecom: "Online",
  store: "Company store",
  franchise: "Franchise store",
  vendor: "Vendor",
  jobwork: "Job-work unit",
  logistics: "Logistics partner",
  contractor: "Contractor",
  agency: "Manpower agency",
};

export function unitKindLabel(kind: UnitKind | string): string {
  return KIND_LABELS[kind as UnitKind] ?? kind;
}

function norm(s: string): string {
  return s
    .toLowerCase()
    .normalize("NFKD")
    .replace(/[̀-ͯ]/g, "")
    .replace(/[^a-z0-9\s-]/g, " ")
    .replace(/\s+/g, " ")
    .trim();
}

/**
 * Search units for a place picker: by code, PIN, name, city, state, address or note.
 * Every word of the query must match somewhere; better matches (exact code, PIN,
 * name or city starting with the query) rank first. An empty query lists all units
 * (of the given kinds) in file order.
 */
export function searchUnits(query: string, kinds?: readonly UnitKind[], limit = 20): Unit[] {
  const pool = kinds && kinds.length ? UNITS.filter((u) => kinds.includes(u.kind)) : [...UNITS];
  const q = norm(query);
  if (!q) return pool.slice(0, limit);
  const words = q.split(" ");
  const scored: { u: Unit; score: number; i: number }[] = [];
  pool.forEach((u, i) => {
    const code = u.code.toLowerCase();
    const name = norm(u.name);
    const city = norm(u.city);
    const hay = [code, u.pin, name, city, norm(u.state), norm(u.address ?? ""), norm(u.note ?? ""), norm(unitKindLabel(u.kind))].join(" | ");
    if (!words.every((w) => hay.includes(w))) return;
    let score = 0;
    if (code === q || u.pin === q) score += 100;
    else if (code.startsWith(q)) score += 60;
    else if (u.pin.startsWith(q)) score += 50;
    if (name === q) score += 80;
    else if (name.startsWith(q)) score += 40;
    else if (name.split(" ").some((w) => w.startsWith(words[0]))) score += 20;
    if (city === q) score += 45;
    else if (city.startsWith(q)) score += 30;
    if (u.kind === "corporate" || u.kind === "factory" || u.kind === "warehouse" || u.kind === "ecom") score += 2;
    scored.push({ u, score, i });
  });
  scored.sort((a, b) => b.score - a.score || a.i - b.i);
  return scored.slice(0, limit).map((s) => s.u);
}
