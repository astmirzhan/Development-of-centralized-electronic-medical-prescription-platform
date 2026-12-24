import type { Metadata } from "next";
import { Portal, PortalTitle } from "@/components/portal";
import { requireRole } from "@/lib/auth";
import { isRole } from "@/lib/roles";
import { UserList } from "./user-list";

export const metadata: Metadata = { title: "Users" };

type Props = { searchParams: Promise<{ role?: string | string[]; page?: string | string[] }> };

export default async function AdminDashboard({ searchParams }: Props) {
  const user = await requireRole("admin");
  const params = await searchParams;
  const role = isRole(params.role) ? params.role : undefined;
  const page = /^[1-9]\d{0,5}$/.test(String(params.page)) ? Number(params.page) : 1;

  return (
    <Portal user={user}>
      <PortalTitle role="admin">Admin Portal</PortalTitle>
      <UserList currentUserId={user.id} role={role} page={page} />
    </Portal>
  );
}
