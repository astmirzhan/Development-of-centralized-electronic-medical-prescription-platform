import type { Metadata } from "next";
import { EmptyPanel, Portal, PortalTitle } from "@/components/portal";
import { requireRole } from "@/lib/auth";

export const metadata: Metadata = { title: "Admin Portal" };

export default async function AdminDashboard() {
  const user = await requireRole("admin");
  return (
    <Portal user={user}>
      <PortalTitle role="admin">Admin Portal</PortalTitle>
      <EmptyPanel title="Nothing here yet">
        Users, the medicine catalogue and the audit log will appear on this page.
      </EmptyPanel>
    </Portal>
  );
}
