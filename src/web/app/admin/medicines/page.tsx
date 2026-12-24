import type { Metadata } from "next";
import { Portal, PortalTitle } from "@/components/portal";
import { requireRole } from "@/lib/auth";
import { MedicineCatalogue } from "./medicine-catalogue";

export const metadata: Metadata = { title: "Medicines" };

export default async function MedicinesPage() {
  const user = await requireRole("admin");
  return (
    <Portal user={user}>
      <PortalTitle role="admin">Admin Portal</PortalTitle>
      <MedicineCatalogue />
    </Portal>
  );
}
