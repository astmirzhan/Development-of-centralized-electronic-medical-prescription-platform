const date = new Intl.DateTimeFormat("ru-RU");
const calendarDate = new Intl.DateTimeFormat("ru-RU", { timeZone: "UTC" });

export function formatDate(timestamp: string) {
  return date.format(new Date(timestamp));
}

/** For values without a time, such as a birth date: the time zone must not shift the day. */
export function formatCalendarDate(day: string) {
  return calendarDate.format(new Date(day));
}
