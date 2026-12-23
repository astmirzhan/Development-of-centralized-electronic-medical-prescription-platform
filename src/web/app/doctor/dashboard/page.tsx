import type { Metadata } from "next";
import { redirect } from "next/navigation";
import { Portal } from "@/components/portal";
import { fetchFromApi } from "@/lib/api/server";
import type { PrescriptionList } from "@/lib/api/types";
import { requireRole } from "@/lib/auth";
import { PatientSearch } from "../patient-search";
import { FILTERS, type FilterStatus, parseFilterStatus, registryHref } from "./filters";
import { Registry } from "./registry";

export const metadata: Metadata = { title: "Prescriptions" };

const PAGE_SIZE = 20;

function fetchPrescriptions(doctorId: string, status: FilterStatus, limit = 1, offset = 0) {
  // Without doctor_id a doctor who is also an admin would get everyone's prescriptions.
  const query = new URLSearchParams({
    doctor_id: doctorId,
    limit: String(limit),
    offset: String(offset),
  });
  if (status) query.set("status", status);
  return fetchFromApi<PrescriptionList>(`/prescriptions?${query}`);
}

type Props = { searchParams: Promise<{ status?: string | string[]; page?: string | string[] }> };

export default async function DoctorDashboard({ searchParams }: Props) {
  const user = await requireRole("doctor");
  const params = await searchParams;
  const status = parseFilterStatus(params.status);
  const page = /^[1-9]\d{0,5}$/.test(String(params.page)) ? Number(params.page) : 1;

  // The API has no statistics endpoint, but every list response contains the total.
  const listRequest = fetchPrescriptions(user.id, status, PAGE_SIZE, (page - 1) * PAGE_SIZE);
  const [list, ...totals] = await Promise.all([
    listRequest,
    ...FILTERS.map((filter) =>
      filter.status === status ? listRequest : fetchPrescriptions(user.id, filter.status),
    ),
  ]);

  const pageCount = Math.max(1, Math.ceil(list.total / PAGE_SIZE));
  if (page > pageCount) redirect(registryHref(status, pageCount));

  return (
    <Portal user={user}>
      <h1 className="sr-only">Doctor Clinical Portal</h1>
      <PatientSearch />
      <Registry
        list={list}
        counts={totals.map(({ total }) => total)}
        status={status}
        page={page}
        pageCount={pageCount}
      />
    </Portal>
  );
}
