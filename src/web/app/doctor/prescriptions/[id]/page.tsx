import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { Portal } from "@/components/portal";
import { StatusBadge } from "@/components/status-badge";
import { fetchFromApi } from "@/lib/api/server";
import type { PrescriptionDetail, PrescriptionItem } from "@/lib/api/types";
import { requireRole } from "@/lib/auth";
import { canSignInDevelopment } from "@/lib/dev-signature";
import { formatDate, formatDateTime, formatDays } from "@/lib/format";
import { formatIin } from "@/lib/iin";
import { currentStatus } from "@/lib/prescriptions";
import { CancelPanel } from "./cancel-panel";
import { SignPanel } from "./sign-panel";

export const metadata: Metadata = { title: "Prescription" };

const UUID = /^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$/i;

export default async function PrescriptionPage({ params }: { params: Promise<{ id: string }> }) {
  const user = await requireRole("doctor");
  const { id } = await params;
  if (!UUID.test(id)) notFound();
  const prescription = await fetchFromApi<PrescriptionDetail>(`/prescriptions/${id}`);
  const signature = prescription.signatures?.[0];

  return (
    <Portal user={user}>
      <div>
        <Link
          href="/doctor/dashboard"
          className="inline-block py-2 text-sm font-semibold text-sage-deep underline underline-offset-2 hover:text-charcoal"
        >
          All Prescriptions
        </Link>
        <div className="mt-1 flex flex-wrap items-center gap-x-4 gap-y-2">
          <h1 className="text-2xl font-bold tracking-tight">Prescription</h1>
          <StatusBadge status={currentStatus(prescription)} />
        </div>
        <p className="mt-1 font-mono text-sm wrap-break-word">{prescription.prescription_number}</p>
      </div>

      <SignPanel prescription={prescription} canSign={canSignInDevelopment()} />

      <section className="rounded-2xl border border-line bg-white p-5 sm:p-6">
        <dl className="grid gap-x-6 gap-y-4 text-sm sm:grid-cols-2">
          <Row label="Patient">
            <span translate="no" className="font-semibold">
              {prescription.patient_name}
            </span>
            <span className="block font-mono">IIN {formatIin(prescription.patient_iin)}</span>
          </Row>
          <Row label="Diagnosis">
            <span className="font-semibold">{prescription.icd10_code}</span>{" "}
            <span lang="ru">{prescription.icd10_name_ru}</span>
          </Row>
          <Row label="Clinic">
            <span translate="no">{prescription.clinic_name}</span>
          </Row>
          <Row label="Valid until">{formatDate(prescription.valid_until)}</Row>
          <Row label="Created">{formatDateTime(prescription.created_at)}</Row>
          {signature && (
            <Row label="Signed">
              {formatDateTime(signature.signed_at)}
              <span className="block">Certificate {signature.cert_serial_number}</span>
            </Row>
          )}
          {prescription.cancelled_at && (
            <Row label="Cancelled">
              {formatDateTime(prescription.cancelled_at)}
              <span className="block">
                Reason: {prescription.cancellation_reason || "not recorded"}
              </span>
            </Row>
          )}
          {prescription.justification && (
            <Row label="Clinical justification">
              <span className="whitespace-pre-line">{prescription.justification}</span>
            </Row>
          )}
          {prescription.notes && (
            <Row label="Notes">
              <span className="whitespace-pre-line">{prescription.notes}</span>
            </Row>
          )}
        </dl>
        <h2 className="mt-6 text-lg font-bold">Medicines</h2>
        <ol className="mt-1 text-sm">
          {prescription.items.map((item) => (
            <Medicine key={item.id} item={item} />
          ))}
        </ol>
      </section>

      <CancelPanel prescription={prescription} />
    </Portal>
  );
}

function Row({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="min-w-0">
      <dt className="text-xs text-muted">{label}</dt>
      <dd className="mt-0.5 wrap-break-word">{children}</dd>
    </div>
  );
}

function Medicine({ item }: { item: PrescriptionItem }) {
  return (
    <li className="border-b border-line py-4 wrap-break-word last:border-0 last:pb-0">
      <p className="font-semibold">
        {item.inn_name_en}, {item.form_type}
      </p>
      <p className="mt-0.5">
        {item.dosage_value} {item.dosage_unit}, {item.frequency}, {formatDays(item.duration_days)}
      </p>
      <p className="mt-0.5">
        Dispensed {item.quantity_dispensed} of {item.quantity_prescribed}
      </p>
      {item.instruction_text && <p className="mt-0.5">{item.instruction_text}</p>}
    </li>
  );
}
