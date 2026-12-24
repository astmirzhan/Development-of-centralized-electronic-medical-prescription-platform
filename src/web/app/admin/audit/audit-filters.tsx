"use client";

import { useId, useState } from "react";
import { buttonClass } from "@/components/button";
import { Combobox } from "@/components/combobox";
import { controlClass, TextField } from "@/components/fields";
import { api } from "@/lib/api/client";
import type { AdminUser, AdminUserList } from "@/lib/api/types";
import { formatIin } from "@/lib/iin";
import { fullName } from "@/lib/names";
import { normalizeSearch } from "@/lib/user-search";
import { EVENT_GROUPS } from "./events";
import { type AuditFilters, parseDay } from "./filters";

async function searchUsers(query: string, signal: AbortSignal) {
  const { users } = await api.get<AdminUserList>(
    `/admin/users?limit=20&q=${encodeURIComponent(normalizeSearch(query))}`,
    signal,
  );
  return users;
}

type AuditFilterFieldsProps = {
  filters: AuditFilters;
  actor: AdminUser | null;
  onChange: (changes: Partial<AuditFilters>) => void;
  onActorChange: (actor: AdminUser | null) => void;
  /** Empty when there is nothing to clear. */
  onClear?: () => void;
};

export function AuditFilterFields({
  filters,
  actor,
  onChange,
  onActorChange,
  onClear,
}: AuditFilterFieldsProps) {
  const eventId = useId();
  const wrongOrder = filters.from && filters.to && filters.from > filters.to;

  return (
    <div className="mt-4 grid items-start gap-5 sm:grid-cols-2 lg:grid-cols-[1.5fr_1.5fr_1fr_1fr]">
      <Combobox
        label="Who did it"
        placeholder="Name, IIN or phone"
        value={actor}
        onChange={onActorChange}
        search={searchUsers}
        getKey={({ id }) => id}
        getLabel={fullName}
        renderOption={(user) => (
          <>
            <span translate="no" className="block font-semibold">
              {fullName(user)}
            </span>
            <span className="block font-mono text-xs text-muted">{formatIin(user.iin)}</span>
          </>
        )}
      />
      <div>
        <label htmlFor={eventId} className="block text-sm font-semibold">
          Event
        </label>
        <select
          id={eventId}
          value={filters.action}
          onChange={(event) => onChange({ action: event.target.value })}
          className={`${controlClass} mt-2 block h-12 px-3 text-charcoal`}
        >
          <option value="">All events</option>
          {EVENT_GROUPS.map(({ label, events }) => (
            <optgroup key={label} label={label}>
              {Object.entries(events).map(([action, eventLabel]) => (
                <option key={action} value={action}>
                  {eventLabel}
                </option>
              ))}
            </optgroup>
          ))}
        </select>
      </div>
      <DayField label="From" value={filters.from} onChange={(from) => onChange({ from })} />
      <DayField
        label="To"
        value={filters.to}
        onChange={(to) => onChange({ to })}
        error={wrongOrder ? "It is earlier than the first date." : undefined}
      />
      {onClear && (
        <button
          type="button"
          onClick={onClear}
          className={`justify-self-start ${buttonClass("compact")}`}
        >
          Clear Filters
        </button>
      )}
    </div>
  );
}

type DayFieldProps = {
  label: string;
  value: string;
  onChange: (day: string) => void;
  error?: string;
};

function DayField({ label, value, onChange, error }: DayFieldProps) {
  const [text, setText] = useState(value);
  const [lastValue, setLastValue] = useState(value);
  // The address changed from outside: "Back" or "Clear Filters".
  if (value !== lastValue) {
    setLastValue(value);
    setText(value);
  }

  function handleChange(next: string) {
    setText(next);
    // While the year is being typed the browser reports dates like 0002-12-25.
    if (!next || parseDay(next)) onChange(next);
  }

  return (
    <TextField label={label} type="date" value={text} onChange={handleChange} error={error} />
  );
}
