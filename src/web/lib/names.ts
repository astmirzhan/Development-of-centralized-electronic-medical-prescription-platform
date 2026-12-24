type PersonName = { first_name: string; last_name: string; middle_name?: string };

export function fullName({ last_name, first_name, middle_name }: PersonName) {
  return [last_name, first_name, middle_name].filter(Boolean).join(" ");
}
