import { Activity, LogOut } from "lucide-react";
import { logout } from "@/app/login/actions";
import type { UserProfile } from "@/lib/api/types";
import { ROLE_LABELS } from "@/lib/roles";
import { RoleIcon } from "./role-icon";

export function Header({ user }: { user?: UserProfile }) {
  return (
    <header className="border-b border-line bg-white">
      <div className="mx-auto flex h-16 max-w-7xl items-center justify-between gap-4 px-6">
        <div className="flex min-w-0 items-center gap-3">
          <span className="flex size-9 shrink-0 items-center justify-center rounded-lg bg-sage text-white">
            <Activity aria-hidden className="size-5" />
          </span>
          <div className="min-w-0">
            <p translate="no" className="font-bold leading-tight">
              e-Prescription
            </p>
            <p className="hidden text-xs text-muted sm:block">
              Centralized Electronic Medical Prescription Platform
            </p>
          </div>
        </div>
        {user && <Account user={user} />}
      </div>
    </header>
  );
}

function Account({ user }: { user: UserProfile }) {
  const role = user.roles[0];
  return (
    <div className="flex min-w-0 items-center gap-2">
      <div className="flex min-w-0 items-center gap-2.5 rounded-xl border border-line px-3 py-1.5">
        <span className="flex size-7 shrink-0 items-center justify-center rounded-full bg-mint text-sage-deep">
          <RoleIcon role={role} className="size-3.5" />
        </span>
        <div className="min-w-0 leading-tight">
          <p translate="no" className="truncate text-sm font-semibold">
            {user.first_name} {user.last_name}
          </p>
          <p className="text-xs text-muted">{ROLE_LABELS[role]}</p>
        </div>
      </div>
      <form action={logout}>
        <button
          type="submit"
          aria-label="Sign out"
          title="Sign out"
          className="flex size-10 items-center justify-center rounded-xl border border-line text-danger transition-colors hover:bg-danger-soft"
        >
          <LogOut aria-hidden className="size-4" />
        </button>
      </form>
    </div>
  );
}
