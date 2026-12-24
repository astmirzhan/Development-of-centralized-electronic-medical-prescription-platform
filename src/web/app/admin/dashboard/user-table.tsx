import { Badge } from "@/components/status-badge";
import type { AdminUser, Role } from "@/lib/api/types";
import { formatDate } from "@/lib/format";
import { formatIin } from "@/lib/iin";
import { fullName } from "@/lib/names";
import { ROLE_LABELS } from "@/lib/roles";

const COLUMNS = ["User", "Role", "Contacts", "Added", "Status"];

const ROLE_COLORS: Record<Role, string> = {
  doctor: "border-sage/20 bg-mint text-sage-deep",
  pharmacist: "border-warning/20 bg-warning-soft text-warning",
  patient: "border-line bg-ivory text-charcoal",
  admin: "border-sage-deep bg-sage-deep text-white",
};

/** A table on wide screens. On narrow ones every row becomes a block, without side scrolling. */
export function UserTable({ users }: { users: AdminUser[] }) {
  return (
    <table className="mt-2 block w-full text-left text-sm lg:table">
      <thead className="hidden border-b border-line text-muted lg:table-header-group">
        <tr>
          {COLUMNS.map((label) => (
            <th key={label} scope="col" className="py-3 pr-5 font-semibold last:pr-0">
              {label}
            </th>
          ))}
        </tr>
      </thead>
      <tbody className="block lg:table-row-group">
        {users.map((user) => (
          <UserRow key={user.id} user={user} />
        ))}
      </tbody>
    </table>
  );
}

const cellClass = "block min-w-0 align-top lg:table-cell lg:py-4 lg:pr-5";

function UserRow({ user }: { user: AdminUser }) {
  return (
    <tr className="grid grid-cols-[1fr_auto] gap-x-5 gap-y-2.5 border-b border-line py-5 last:border-0 last:pb-0 lg:table-row">
      <td className={`${cellClass} lg:max-w-72`}>
        <p translate="no" className="font-semibold wrap-break-word">
          {fullName(user)}
        </p>
        <p className="font-mono text-xs text-muted">{formatIin(user.iin)}</p>
      </td>
      <td className={`${cellClass} col-span-2`}>
        <ul className="flex flex-wrap gap-1.5">
          {user.roles.map((role) => (
            <li key={role}>
              <Badge color={ROLE_COLORS[role]}>{ROLE_LABELS[role]}</Badge>
            </li>
          ))}
        </ul>
      </td>
      <td className={`${cellClass} col-span-2 lg:max-w-64`}>
        <p className="tabular-nums">{user.phone}</p>
        <p className="text-xs text-muted wrap-break-word">{user.email}</p>
      </td>
      <td className={`${cellClass} col-span-2 text-xs text-muted lg:text-sm lg:text-charcoal`}>
        <span className="lg:hidden">Added </span>
        <span className="tabular-nums">{formatDate(user.created_at)}</span>
      </td>
      <td className={`${cellClass} col-start-2 row-start-1 lg:pr-0`}>
        {user.is_active ? (
          <Badge color="border-sage/20 bg-mint text-sage-deep">Active</Badge>
        ) : (
          <Badge color="border-danger/20 bg-danger-soft text-danger">Suspended</Badge>
        )}
      </td>
    </tr>
  );
}
