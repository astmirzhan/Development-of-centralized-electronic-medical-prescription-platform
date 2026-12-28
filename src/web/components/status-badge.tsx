import type { PrescriptionStatus } from "@/lib/api/types";

const STATUSES: Record<PrescriptionStatus, { label: string; color: string }> = {
  draft: { label: "Draft", color: "border-line bg-ivory text-charcoal" },
  active: { label: "Active", color: "border-sage/20 bg-mint text-sage-deep" },
  partially_dispensed: {
    label: "Partly dispensed",
    color: "border-warning/20 bg-warning-soft text-warning",
  },
  fully_dispensed: { label: "Dispensed", color: "border-info/20 bg-info-soft text-info" },
  expired: { label: "Expired", color: "border-danger/20 bg-danger-soft text-danger" },
  cancelled: { label: "Cancelled", color: "border-danger/20 bg-danger-soft text-danger" },
};

export function Badge({ color, children }: { color: string; children: string }) {
  return (
    <span
      className={`inline-block whitespace-nowrap rounded-full border px-3 py-1 text-xs font-semibold ${color}`}
    >
      {children}
    </span>
  );
}

export function StatusBadge({ status }: { status: PrescriptionStatus }) {
  const { label, color } = STATUSES[status];
  return <Badge color={color}>{label}</Badge>;
}
