import type { Metadata } from "next";
import { Portal } from "@/components/portal";
import { requireRole } from "@/lib/auth";
import { UserForm } from "./user-form";

export const metadata: Metadata = { title: "Add User" };

export default async function NewUserPage() {
  const user = await requireRole("admin");
  return (
    <Portal user={user}>
      <h1 className="text-2xl font-bold tracking-tight">Add User</h1>
      <UserForm />
    </Portal>
  );
}
