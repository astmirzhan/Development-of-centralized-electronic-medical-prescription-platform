import { ArrowLeft, Lock, ShieldAlert } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";
import { redirect } from "next/navigation";
import { logout } from "@/app/login/actions";
import { buttonClass } from "@/components/button";
import { Header } from "@/components/header";
import { requireUser } from "@/lib/auth";
import { dashboardPath, isRole, ROLE_LABELS } from "@/lib/roles";

export const metadata: Metadata = { title: "Access Restricted" };

type Props = { searchParams: Promise<{ area?: string | string[] }> };

export default async function ForbiddenPage({ searchParams }: Props) {
  const user = await requireUser();
  const { area } = await searchParams;
  const home = dashboardPath(user.roles[0]);
  if (!isRole(area) || user.roles.includes(area)) redirect(home);

  const details = [
    { label: "Requested section", value: `/${area}`, mono: true },
    { label: "Allowed role", value: ROLE_LABELS[area] },
    { label: "Signed in as", value: `${user.first_name} ${user.last_name}` },
    { label: "Your role", value: user.roles.map((role) => ROLE_LABELS[role]).join(", ") },
  ];

  return (
    <>
      <Header user={user} />
      <main className="mx-auto max-w-3xl px-6 py-14">
        <section className="rounded-2xl border border-line bg-white p-8 shadow-lg shadow-charcoal/5">
          <div className="flex items-center gap-4">
            <span className="flex size-13 shrink-0 items-center justify-center rounded-xl border border-danger/20 bg-danger-soft text-danger">
              <ShieldAlert aria-hidden className="size-6" />
            </span>
            <div>
              <h1 className="text-2xl font-bold tracking-tight">Access Restricted</h1>
              <p className="mt-0.5 text-sm">Your role does not have access to this page.</p>
            </div>
          </div>

          <dl className="mt-6 grid gap-x-8 gap-y-4 rounded-xl border border-line bg-ivory p-5 sm:grid-cols-2">
            {details.map(({ label, value, mono }) => (
              <div key={label} className="min-w-0">
                <dt className="text-xs text-muted">{label}</dt>
                <dd className={`mt-0.5 text-sm font-semibold wrap-break-word ${mono ? "font-mono" : ""}`}>
                  {value}
                </dd>
              </div>
            ))}
          </dl>

          <div className="mt-6 flex flex-wrap gap-3">
            <Link href={home} className={buttonClass("primary")}>
              <ArrowLeft aria-hidden className="size-4" />
              Return to My Dashboard
            </Link>
            <form action={logout}>
              <button type="submit" className={buttonClass("secondary")}>
                <Lock aria-hidden className="size-4" />
                Switch User
              </button>
            </form>
          </div>
        </section>
      </main>
    </>
  );
}
