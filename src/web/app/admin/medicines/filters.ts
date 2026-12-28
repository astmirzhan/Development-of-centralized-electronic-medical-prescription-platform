/** The most the API returns. It has no pages and no total, only a search. */
export const MEDICINES_LIMIT = 100;

export function medicinesApiPath(search: string) {
  const query = new URLSearchParams({
    limit: String(MEDICINES_LIMIT),
    include_inactive: "true",
  });
  if (search) query.set("q", search);
  return `/catalogs/medications?${query}`;
}
