import { Lock, Pill, Stethoscope, User } from "lucide-react";
import type { Role } from "@/lib/api/types";

const ICONS = { doctor: Stethoscope, pharmacist: Pill, patient: User, admin: Lock };

export function RoleIcon({ role, className }: { role: Role; className?: string }) {
  const Icon = ICONS[role];
  return <Icon aria-hidden className={className} />;
}
