/** The API stores an IIN and a phone without spaces, but people type "840315 301294". */
export function normalizeSearch(text: string) {
  const trimmed = text.trim();
  return /^[\d\s()+-]+$/.test(trimmed) ? trimmed.replace(/[^\d+]/g, "") : trimmed;
}
