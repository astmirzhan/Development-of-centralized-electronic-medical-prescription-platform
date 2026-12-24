// The server may run in UTC, so the time zone is set explicitly.
const date = new Intl.DateTimeFormat("ru-RU", { timeZone: "Asia/Almaty" });
const dateTime = new Intl.DateTimeFormat("ru-RU", {
  timeZone: "Asia/Almaty",
  dateStyle: "short",
  timeStyle: "short",
});
const preciseTime = new Intl.DateTimeFormat("ru-RU", {
  timeZone: "Asia/Almaty",
  dateStyle: "short",
  timeStyle: "medium",
});
const calendarDate = new Intl.DateTimeFormat("ru-RU", { timeZone: "UTC" });

export function formatDate(timestamp: string) {
  return date.format(new Date(timestamp));
}

export function formatDateTime(timestamp: string) {
  return dateTime.format(new Date(timestamp));
}

/** The current day in Kazakhstan, like "2026-12-25". The Canadian format has this order. */
export function today() {
  return new Intl.DateTimeFormat("en-CA", { timeZone: "Asia/Almaty" }).format(new Date());
}

/** With seconds, for the audit log. */
export function formatPreciseTime(timestamp: string) {
  return preciseTime.format(new Date(timestamp));
}

/** For values without a time, such as a birth date: the time zone must not shift the day. */
export function formatCalendarDate(day: string) {
  return calendarDate.format(new Date(day));
}

export function formatDays(count: number) {
  return `${count} ${count === 1 ? "day" : "days"}`;
}
