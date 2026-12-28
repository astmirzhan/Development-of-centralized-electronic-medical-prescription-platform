import { getUser } from "@/lib/auth";
import { canSignInDevelopment, createDevSignature } from "@/lib/dev-signature";

/** Stands in for NCALayer during development. Signs only as the signed-in doctor. */
export async function POST(request: Request) {
  if (!canSignInDevelopment()) return new Response(null, { status: 404 });

  const user = await getUser();
  if (!user) return new Response(null, { status: 401 });
  if (!user.roles.includes("doctor")) return new Response(null, { status: 403 });

  const body = await request.json().catch(() => null);
  const hash = body?.payload_hash;
  if (typeof hash !== "string" || !/^[0-9a-f]{64}$/.test(hash)) {
    return new Response(null, { status: 400 });
  }
  return Response.json({ cms_signature: createDevSignature(user.iin, hash) });
}
