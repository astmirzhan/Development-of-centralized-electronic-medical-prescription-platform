import { Activity, LogOut } from "lucide-react";
import { logout } from "@/app/login/actions";
import type { Role, UserProfile } from "@/lib/api/types";
import { ROLE_LABELS } from "@/lib/roles";
import { NavLinks } from "./nav-links";
import { RoleIcon } from "./role-icon";

const NAVIGATION: Partial<Record<Role, { href: string; label: string }[]>> = {
  doctor: [
    { href: "/doctor/dashboard", label: "Prescriptions" },
    { href: "/doctor/patients", label: "Patients" },
  ],
  pharmacist: [{ href: "/pharmacist/dashboard", label: "Pharmacy" }],
  admin: [
    { href: "/admin/dashboard", label: "Users" },
    { href: "/admin/medicines", label: "Medicines" },
    { href: "/admin/audit", label: "Audit Log" },
  ],
};

export function Header({ user }: { user?: UserProfile }) {
  // A user with two roles needs the pages of both.
  const links = user?.roles.flatMap((role) => NAVIGATION[role] ?? []) ?? [];
  return (
    <header className="border-b border-line bg-white">
      <div className="mx-auto flex min-h-16 max-w-6xl flex-wrap items-center gap-x-8 px-4 sm:px-6">
        <div className="flex h-16 items-center gap-3">
          <span className="flex size-9 shrink-0 items-center justify-center rounded-lg bg-sage text-white">
            <Activity aria-hidden className="size-5" />
          </span>
          <div className="min-w-0">
            <p translate="no" className="whitespace-nowrap font-bold leading-tight">
              e-Prescription
            </p>
            <p className="hidden text-xs text-muted xl:block">
              Centralized Electronic Medical Prescription Platform
            </p>
          </div>
        </div>
        {links.length > 1 && (
          <div className="order-last w-full pb-2 lg:order-none lg:w-auto lg:pb-0">
            <NavLinks links={links} />
          </div>
        )}
        {user && <Account user={user} />}
      </div>
    </header>
  );
}

function Account({ user }: { user: UserProfile }) {
  const role = user.roles[0];
  return (
    <div className="ml-auto flex min-w-0 items-center gap-2">
      <div className="hidden min-w-0 items-center gap-2.5 sm:flex">
        <span className="flex size-7 shrink-0 items-center justify-center rounded-full bg-mint text-sage-deep">
          <RoleIcon role={role} className="size-3.5" />
        </span>
        <div className="min-w-0 leading-tight">
          <p translate="no" className="truncate text-sm font-semibold">
            {user.first_name} {user.last_name}
          </p>
          <p className="text-xs text-muted">
            {user.roles.map((item) => ROLE_LABELS[item]).join(", ")}
          </p>
        </div>
      </div>
      <form action={logout}>
        <button
          type="submit"
          aria-label="Sign out"
          title="Sign out"
          className="-mr-3.5 flex size-11 items-center justify-center rounded-xl text-danger transition-colors hover:bg-danger-soft"
        >
          <LogOut aria-hidden className="size-4" />
        </button>
      </form>
    </div>
  );
}
