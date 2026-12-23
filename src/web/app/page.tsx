import { redirect } from "next/navigation";
import { requireUser } from "@/lib/auth";
import { dashboardPath } from "@/lib/roles";

export default async function HomePage() {
  const user = await requireUser();
  redirect(dashboardPath(user.roles[0]));
}
