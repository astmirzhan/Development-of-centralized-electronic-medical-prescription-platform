import type { Role, UserProfile } from "@/lib/api/types";
import { Header } from "./header";
import { RoleIcon } from "./role-icon";

export function Portal({ user, children }: { user: UserProfile; children: React.ReactNode }) {
  return (
    <>
      <Header user={user} />
      <main className="mx-auto max-w-6xl space-y-6 px-4 py-6 sm:px-6">{children}</main>
    </>
  );
}

export function PortalTitle({ role, children }: { role: Role; children: string }) {
  return (
    <div className="flex items-center gap-4">
      <span className="flex size-11 shrink-0 items-center justify-center rounded-xl border border-sage/20 bg-mint text-sage-deep">
        <RoleIcon role={role} className="size-5" />
      </span>
      <h1 className="text-2xl font-bold tracking-tight">{children}</h1>
    </div>
  );
}

export function EmptyPanel({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <section className="rounded-2xl border border-line bg-white p-6 sm:px-8 sm:py-10">
      <h2 className="text-lg font-bold">{title}</h2>
      <p className="mt-1.5 max-w-prose text-sm leading-relaxed">{children}</p>
    </section>
  );
}
