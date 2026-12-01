/** Small console vocabulary shared by the case list and the case report. */
import type { Priority, Status } from "../data/types";
import { STATUS_LABEL, categoryShort, priorityLabel } from "./labels";

export function PriorityBadge({ p }: { p?: Priority }) {
  if (!p) return <span className="cx-none">–</span>;
  return (
    <span className={`cx-prio cx-prio-${p}`}>
      <i aria-hidden />
      {priorityLabel(p)}
    </span>
  );
}

export function StatusPill({ s }: { s: Status }) {
  return <span className={`cx-status cx-status-${s}`}>{STATUS_LABEL[s]}</span>;
}

export function CategoryChip({ id }: { id?: string }) {
  if (!id) return null;
  return (
    <span className={`cx-cat cx-cat-${id}`} title={categoryShort(id)}>
      {categoryShort(id)}
    </span>
  );
}

export function KindChip({ kind }: { kind: "service" | "hr" }) {
  return <span className={`cx-kind cx-kind-${kind}`}>{kind === "service" ? "Customer care" : "HR"}</span>;
}

export function FiledHere() {
  return (
    <span className="cx-filed" title="Filed in this browser">
      Filed here
    </span>
  );
}
