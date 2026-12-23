import type { Role, UserProfile } from "@/lib/api/types";
import { Header } from "./header";
import { RoleIcon } from "./role-icon";

type PortalProps = {
  user: UserProfile;
  role: Role;
  title: string;
  actions?: React.ReactNode;
  children: React.ReactNode;
};

export function Portal({ user, role, title, actions, children }: PortalProps) {
  return (
    <>
      <Header user={user} />
      <main className="mx-auto max-w-6xl px-6 py-6">
        <div className="flex items-center gap-4">
          <span className="flex size-11 shrink-0 items-center justify-center rounded-xl border border-sage/20 bg-mint text-sage-deep">
            <RoleIcon role={role} className="size-5" />
          </span>
          <h1 className="text-2xl font-bold tracking-tight">{title}</h1>
          {actions && <div className="ml-auto flex flex-wrap gap-3">{actions}</div>}
        </div>
        <div className="mt-6">{children}</div>
      </main>
    </>
  );
}

export function EmptyPanel({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <section className="rounded-2xl border border-line bg-white px-8 py-10">
      <h2 className="text-lg font-bold">{title}</h2>
      <p className="mt-1.5 max-w-prose text-sm leading-relaxed">{children}</p>
    </section>
  );
}
