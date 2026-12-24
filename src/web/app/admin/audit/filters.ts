export const PAGE_SIZE = 25;

export type AuditFilters = {
  action: string;
  /** Calendar days in Kazakhstan, like "2026-12-25". */
  from: string;
  to: string;
};

export function parseDay(value: unknown) {
  if (typeof value !== "string" || !/^20\d{2}-\d{2}-\d{2}$/.test(value)) return "";
  return Number.isNaN(Date.parse(value)) ? "" : value;
}

/** The chosen user is left out on purpose: browser history would show whose actions were read. */
export function auditHref({ action, from, to }: AuditFilters, page = 1) {
  const query = new URLSearchParams();
  if (action) query.set("action", action);
  if (from) query.set("from", from);
  if (to) query.set("to", to);
  if (page > 1) query.set("page", String(page));
  return query.size > 0 ? `/admin/audit?${query}` : "/admin/audit";
}

export function auditApiPath(
  { action, from, to }: AuditFilters,
  actorId: string | undefined,
  page: number,
  limit = PAGE_SIZE,
) {
  const query = new URLSearchParams({
    limit: String(limit),
    offset: String((page - 1) * limit),
  });
  if (action) query.set("action", action);
  if (actorId) query.set("actor_id", actorId);
  // The API reads a plain date as a day in UTC, which starts at 5 in the morning here.
  if (from) query.set("from", `${from}T00:00:00+05:00`);
  if (to) query.set("to", `${to}T23:59:59.999999+05:00`);
  return `/admin/audit-logs?${query}`;
}
