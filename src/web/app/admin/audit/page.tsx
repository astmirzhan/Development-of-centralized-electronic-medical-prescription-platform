import type { Metadata } from "next";
import { Portal, PortalTitle } from "@/components/portal";
import { requireRole } from "@/lib/auth";
import { AuditLog } from "./audit-log";
import { isEvent } from "./events";
import { parseDay } from "./filters";
import { IntegrityCheck } from "./integrity-check";

export const metadata: Metadata = { title: "Audit Log" };

type Props = { searchParams: Promise<Record<string, string | string[] | undefined>> };

export default async function AuditPage({ searchParams }: Props) {
  const user = await requireRole("admin");
  const params = await searchParams;
  const filters = {
    action: isEvent(params.action) ? params.action : "",
    from: parseDay(params.from),
    to: parseDay(params.to),
  };
  const page = /^[1-9]\d{0,5}$/.test(String(params.page)) ? Number(params.page) : 1;

  return (
    <Portal user={user}>
      <PortalTitle role="admin">Admin Portal</PortalTitle>
      <IntegrityCheck />
      <AuditLog filters={filters} page={page} />
    </Portal>
  );
}
