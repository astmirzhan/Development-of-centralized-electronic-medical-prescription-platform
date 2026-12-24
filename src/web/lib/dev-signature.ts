import "server-only";
import { createHmac } from "node:crypto";

const CERT_SERIAL = "DEV-TEST-CERT";
const OCSP_STATUS = "GOOD";

/** NODE_ENV is set by Next.js itself, so a production build can never sign this way. */
function devSecret() {
  return process.env.NODE_ENV === "development" ? process.env.NCA_MOCK_SECRET : undefined;
}

export function canSignInDevelopment() {
  return Boolean(devSecret());
}

/** Test envelope in the format of MockVerifier in src/backend/internal/pki/mock_verifier.go. */
export function createDevSignature(signerIin: string, payloadHash: string) {
  const secret = devSecret();
  if (!secret) return null;
  const mac = createHmac("sha256", secret)
    .update([signerIin, CERT_SERIAL, payloadHash, OCSP_STATUS].join("|"))
    .digest("hex");
  const envelope = {
    signer_iin: signerIin,
    cert_serial: CERT_SERIAL,
    data_hash: payloadHash,
    ocsp_status: OCSP_STATUS,
    mac,
  };
  return Buffer.from(JSON.stringify(envelope)).toString("base64");
}
