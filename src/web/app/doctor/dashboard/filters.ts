// No "expired" here: the backend keeps such prescriptions under their old status.
export const FILTERS = [
  { status: undefined, label: "All" },
  { status: "active", label: "Active" },
  { status: "draft", label: "Drafts" },
  { status: "partially_dispensed", label: "Partly Dispensed" },
  { status: "fully_dispensed", label: "Dispensed" },
  { status: "cancelled", label: "Cancelled" },
] as const;

export type FilterStatus = (typeof FILTERS)[number]["status"];

export function parseFilterStatus(value: unknown): FilterStatus {
  return FILTERS.find(({ status }) => status === value)?.status;
}

export function registryHref(status: FilterStatus, page = 1) {
  const query = new URLSearchParams();
  if (status) query.set("status", status);
  if (page > 1) query.set("page", String(page));
  return query.size > 0 ? `/doctor/dashboard?${query}` : "/doctor/dashboard";
}
