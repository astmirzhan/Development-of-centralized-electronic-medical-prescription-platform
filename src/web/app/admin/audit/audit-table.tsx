import { Badge } from "@/components/status-badge";
import type { AuditEntry } from "@/lib/api/types";
import { formatPreciseTime } from "@/lib/format";
import { formatIin } from "@/lib/iin";
import { eventDetails, eventLabel, isAlarming } from "./events";

const COLUMNS = ["Time", "Who", "Event", "Details"];

/** A table on wide screens. On narrow ones every row becomes a block, without side scrolling. */
export function AuditTable({ entries }: { entries: AuditEntry[] }) {
  return (
    <table className="mt-2 block w-full text-left text-sm lg:table">
      <thead className="hidden border-b border-line text-muted lg:table-header-group">
        <tr>
          {COLUMNS.map((label) => (
            <th key={label} scope="col" className="py-3 pr-5 font-semibold last:pr-0">
              {label}
            </th>
          ))}
        </tr>
      </thead>
      <tbody className="block lg:table-row-group">
        {entries.map((entry) => (
          <AuditRow key={entry.id} entry={entry} />
        ))}
      </tbody>
    </table>
  );
}

const cellClass = "block min-w-0 align-top lg:table-cell lg:py-4 lg:pr-5";

function AuditRow({ entry }: { entry: AuditEntry }) {
  const details = eventDetails(entry);
  return (
    <tr className="block space-y-2 border-b border-line py-5 last:border-0 last:pb-0 lg:table-row">
      <td className={`${cellClass} whitespace-nowrap tabular-nums`}>
        {formatPreciseTime(entry.created_at)}
      </td>
      <td className={`${cellClass} lg:max-w-52`}>
        {entry.actor_id ? (
          <>
            <p translate="no" className="font-semibold wrap-break-word">
              {entry.actor_name}
            </p>
            <p className="font-mono text-xs text-muted">{formatIin(entry.actor_iin ?? "")}</p>
          </>
        ) : (
          <p className="text-muted">Not signed in</p>
        )}
      </td>
      <td className={cellClass}>
        <Badge
          color={
            isAlarming(entry.action)
              ? "border-danger/20 bg-danger-soft text-danger"
              : "border-line bg-ivory text-charcoal"
          }
        >
          {eventLabel(entry)}
        </Badge>
      </td>
      <td className={`${cellClass} lg:w-[42%] lg:pr-0`}>
        <dl className="empty:hidden">
          {details.map(({ label, value }) => (
            <div key={label} className="wrap-anywhere">
              <dt className="inline text-muted">{label}: </dt>
              <dd className="inline">{value}</dd>
            </div>
          ))}
        </dl>
        <TechnicalDetails entry={entry} />
      </td>
    </tr>
  );
}

function TechnicalDetails({ entry }: { entry: AuditEntry }) {
  const rows = [
    ["Record", entry.id],
    ["Action", entry.action],
    ["Object", [entry.entity_type, entry.entity_id].filter(Boolean).join(" ")],
    ["IP address", entry.ip_address],
    ["Browser", entry.user_agent],
    ["Data", entry.payload && JSON.stringify(entry.payload)],
    ["Hash", entry.record_hash],
    ["Previous hash", entry.prev_record_hash],
  ].filter(([, value]) => value);

  return (
    <details className="text-xs">
      <summary className="w-fit cursor-pointer rounded py-1 font-semibold text-sage-deep hover:text-charcoal">
        Technical details
      </summary>
      <dl className="mt-1 space-y-1">
        {rows.map(([label, value]) => (
          <div key={label} className="wrap-anywhere">
            <dt className="inline text-muted">{label}: </dt>
            <dd className="inline font-mono">{value}</dd>
          </div>
        ))}
      </dl>
    </details>
  );
}
