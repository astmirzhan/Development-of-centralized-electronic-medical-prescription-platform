/** Accepts a comma too: "2,5" is the usual spelling in Kazakhstan. */
export function parseDose(value: string) {
  // The database keeps 8 digits before the point and 2 after it.
  return /^\d{1,8}([.,]\d{1,2})?$/.test(value.trim()) ? Number(value.replace(",", ".")) : NaN;
}

export function checkDose(value: string) {
  if (!value.trim()) return "Enter the dose.";
  return parseDose(value) > 0 ? undefined : "Enter a number above 0, for example 2.5.";
}

export function checkWholeNumber(value: string, max: number, emptyMessage: string) {
  if (!value.trim()) return emptyMessage;
  const number = /^\d+$/.test(value.trim()) ? Number(value) : NaN;
  return number >= 1 && number <= max ? undefined : `Enter a whole number from 1 to ${max}.`;
}
