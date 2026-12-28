import { buttonClass } from "@/components/button";
import { Badge } from "@/components/status-badge";
import type { AdminUser, Role } from "@/lib/api/types";
import { formatDate } from "@/lib/format";
import { formatIin } from "@/lib/iin";
import { fullName } from "@/lib/names";
import { ROLE_LABELS } from "@/lib/roles";
import type { UserAction } from "./user-dialogs";

const COLUMNS = ["User", "Role and Workplace", "Contacts", "Added", "Status", "Actions"];

const ROLE_COLORS: Record<Role, string> = {
  doctor: "border-sage/20 bg-mint text-sage-deep",
  pharmacist: "border-warning/20 bg-warning-soft text-warning",
  patient: "border-line bg-ivory text-charcoal",
  admin: "border-sage-deep bg-sage-deep text-white",
};

type UserTableProps = {
  users: AdminUser[];
  currentUserId: string;
  onAction: (action: UserAction) => void;
};

/** A table on wide screens. On narrow ones every row becomes a block, without side scrolling. */
export function UserTable({ users, currentUserId, onAction }: UserTableProps) {
  return (
    <table className="mt-2 block w-full text-left text-sm lg:table">
      <thead className="hidden border-b border-line text-muted lg:table-header-group">
        <tr>
          {COLUMNS.map((label) => (
            <th
              key={label}
              scope="col"
              className={`py-3 pr-5 font-semibold last:pr-0 ${label === "Added" ? hiddenOnLaptop : ""}`}
            >
              {label}
            </th>
          ))}
        </tr>
      </thead>
      <tbody className="block lg:table-row-group">
        {users.map((user) => (
          <UserRow
            key={user.id}
            user={user}
            isCurrentUser={user.id === currentUserId}
            onAction={onAction}
          />
        ))}
      </tbody>
    </table>
  );
}

// Between 1024 and 1280 px there is no room for every column.
const hiddenOnLaptop = "lg:hidden xl:table-cell";
const cellClass = "block min-w-0 align-top lg:table-cell lg:py-4 lg:pr-5";

type UserRowProps = {
  user: AdminUser;
  isCurrentUser: boolean;
  onAction: (action: UserAction) => void;
};

function UserRow({ user, isCurrentUser, onAction }: UserRowProps) {
  return (
    <tr className="grid grid-cols-[1fr_auto] gap-x-5 gap-y-2.5 border-b border-line py-5 last:border-0 last:pb-0 lg:table-row">
      <td className={`${cellClass} lg:max-w-72`}>
        <p translate="no" className="font-semibold wrap-break-word">
          {fullName(user)}
        </p>
        <p className="font-mono text-xs text-muted">{formatIin(user.iin)}</p>
      </td>
      <td className={`${cellClass} col-span-2 lg:max-w-64`}>
        <ul className="flex flex-wrap gap-1.5">
          {user.roles.map((role) => (
            <li key={role}>
              <Badge color={ROLE_COLORS[role]}>{ROLE_LABELS[role]}</Badge>
            </li>
          ))}
        </ul>
        <Workplace user={user} />
      </td>
      <td className={`${cellClass} col-span-2 lg:max-w-64`}>
        <p className="tabular-nums">{user.phone}</p>
        <p className="text-xs text-muted wrap-break-word">{user.email}</p>
      </td>
      <td className={`col-span-2 block align-top text-xs text-muted xl:py-4 xl:pr-5 xl:text-sm xl:text-charcoal ${hiddenOnLaptop}`}>
        <span className="xl:hidden">Added </span>
        <span className="tabular-nums">{formatDate(user.created_at)}</span>
      </td>
      <td className={`${cellClass} col-start-2 row-start-1`}>
        {user.is_active ? (
          <Badge color="border-sage/20 bg-mint text-sage-deep">Active</Badge>
        ) : (
          <Badge color="border-danger/20 bg-danger-soft text-danger">Suspended</Badge>
        )}
      </td>
      <td className={`${cellClass} col-span-2 lg:py-3 lg:pr-0`}>
        {isCurrentUser ? (
          // Otherwise the last administrator could lock everyone out.
          <p className="text-xs text-muted lg:py-2">This is you</p>
        ) : (
          <div className="flex gap-2">
            <button
              type="button"
              onClick={() => onAction({ type: "roles", user })}
              aria-label={`Roles of ${fullName(user)}`}
              className={buttonClass("compact")}
            >
              Roles
            </button>
            <button
              type="button"
              onClick={() => onAction({ type: "status", user })}
              aria-label={`${user.is_active ? "Suspend" : "Reactivate"} ${fullName(user)}`}
              className={`${buttonClass("compact")} ${user.is_active ? "text-danger" : "text-sage-deep"}`}
            >
              {user.is_active ? "Suspend" : "Reactivate"}
            </button>
          </div>
        )}
      </td>
    </tr>
  );
}

function Workplace({ user }: { user: AdminUser }) {
  // The API keeps the profile after the role is taken away, but then it means nothing.
  const isDoctor = user.roles.includes("doctor");
  const isPharmacist = user.roles.includes("pharmacist");
  if (!isDoctor && !isPharmacist) return null;
  return (
    <div className="mt-2 text-xs text-muted wrap-break-word">
      <p translate="no">{user.organization_name || "No clinic yet"}</p>
      {isDoctor && user.license_number && <p>License {user.license_number}</p>}
      {isPharmacist && user.specialist_cert_number && (
        <p>Certificate {user.specialist_cert_number}</p>
      )}
    </div>
  );
}
