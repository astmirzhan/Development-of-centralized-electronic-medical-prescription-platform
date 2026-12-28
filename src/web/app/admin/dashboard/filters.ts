import type { Role } from "@/lib/api/types";

export const PAGE_SIZE = 20;

export const ROLE_FILTERS: { role?: Role; label: string }[] = [
  { label: "All" },
  { role: "doctor", label: "Doctors" },
  { role: "pharmacist", label: "Pharmacists" },
  { role: "patient", label: "Patients" },
  { role: "admin", label: "Administrators" },
];

/** The search text is left out on purpose: browser history would keep names and IINs. */
export function usersHref(role?: Role, page = 1) {
  const query = new URLSearchParams();
  if (role) query.set("role", role);
  if (page > 1) query.set("page", String(page));
  return query.size > 0 ? `/admin/dashboard?${query}` : "/admin/dashboard";
}

export function usersApiPath(
  role: Role | undefined,
  search: string,
  page: number,
  limit = PAGE_SIZE,
) {
  const query = new URLSearchParams({
    limit: String(limit),
    offset: String((page - 1) * limit),
  });
  if (role) query.set("role", role);
  if (search) query.set("q", search);
  return `/admin/users?${query}`;
}
