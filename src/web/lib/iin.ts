export const IIN_LENGTH = 12;

export function onlyIinDigits(value: string) {
  return value.replace(/\D/g, "").slice(0, IIN_LENGTH);
}

export function formatIin(digits: string) {
  return digits.length > 6 ? `${digits.slice(0, 6)} ${digits.slice(6)}` : digits;
}
