import type { Metadata } from "next";
import { redirect } from "next/navigation";
import { Header } from "@/components/header";
import { getUser } from "@/lib/auth";
import { dashboardPath } from "@/lib/roles";
import { readSession } from "@/lib/session";
import { LoginForm } from "./login-form";

export const metadata: Metadata = { title: "Sign In" };

const NOTICES: Record<string, string> = {
  expired: "Your session has ended. Sign in again.",
  unavailable: "The service is not responding. Try again in a minute.",
};

type Props = { searchParams: Promise<{ reason?: string }> };

export default async function LoginPage({ searchParams }: Props) {
  const { reason } = await searchParams;

  if (!reason) {
    const user = await getUser();
    if (user) redirect(dashboardPath(user.roles[0]));
    const { refreshToken } = await readSession();
    if (refreshToken) redirect("/session/refresh");
  }

  return (
    <>
      <Header />
      <main className="mx-auto grid max-w-6xl gap-10 px-4 py-10 sm:px-6 lg:gap-16 lg:py-14 lg:grid-cols-2">
        <div className="lg:pt-24">
          <h1 className="text-4xl font-bold leading-tight tracking-tight text-balance">
            Unified Electronic Medical Prescription Platform
          </h1>
          <p className="mt-4 max-w-prose leading-relaxed">
            Doctors issue and sign prescriptions. Pharmacists check and dispense them.
            Administrators manage accounts, the medicine catalogue and the audit log.
          </p>
        </div>
        <LoginForm notice={reason ? NOTICES[reason] : undefined} />
      </main>
    </>
  );
}
