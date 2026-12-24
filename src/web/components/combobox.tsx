"use client";

import { Search } from "lucide-react";
import { type KeyboardEvent, useEffect, useId, useState } from "react";
import { FieldError, inputClass, inputIconClass } from "./fields";

const MIN_QUERY_LENGTH = 2;
const TYPING_PAUSE_MS = 250;

type ComboboxProps<T> = {
  label: string;
  placeholder: string;
  value: T | null;
  onChange: (value: T | null) => void;
  /** Must be the same function on every render, otherwise the search repeats. */
  search: (query: string, signal: AbortSignal) => Promise<T[]>;
  getKey: (option: T) => string | number;
  getLabel: (option: T) => string;
  renderOption: (option: T) => React.ReactNode;
  error?: string;
};

type Result<T> = { query: string; options: T[]; failed?: boolean };

/** Search field with a list. Only a value picked from the list counts, typed text does not. */
export function Combobox<T>({
  label,
  placeholder,
  value,
  onChange,
  search,
  getKey,
  getLabel,
  renderOption,
  error,
}: ComboboxProps<T>) {
  const id = useId();
  const [text, setText] = useState("");
  const [open, setOpen] = useState(false);
  const [active, setActive] = useState(-1);
  const [result, setResult] = useState<Result<T>>();

  const query = text.trim();
  const searching = open && !value && query.length >= MIN_QUERY_LENGTH;
  const ready = searching && result?.query === query;
  const options = ready ? result.options : [];

  useEffect(() => {
    if (!searching) return;
    const controller = new AbortController();
    const { signal } = controller;
    const timer = setTimeout(async () => {
      let next: Result<T>;
      try {
        next = { query, options: await search(query, signal) };
      } catch {
        next = { query, options: [], failed: true };
      }
      if (signal.aborted) return;
      setResult(next);
      setActive(-1);
    }, TYPING_PAUSE_MS);
    // A slow answer to an old query must not replace the newer one.
    return () => {
      clearTimeout(timer);
      controller.abort();
    };
  }, [searching, query, search]);

  function select(option: T) {
    onChange(option);
    setText("");
    setOpen(false);
  }

  function handleType(nextText: string) {
    setText(nextText);
    setOpen(true);
    setActive(-1);
    if (value) onChange(null);
  }

  function moveTo(index: number) {
    setActive(index);
    document.getElementById(`${id}-option-${index}`)?.scrollIntoView({ block: "nearest" });
  }

  function handleKeyDown(event: KeyboardEvent) {
    if (event.key === "Escape") setOpen(false);
    if (event.key === "Enter" && !value) {
      // Enter picks an option here, it must not submit the form.
      event.preventDefault();
      if (options[active]) select(options[active]);
    }
    if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      setOpen(true);
      if (options.length === 0) return;
      const last = options.length - 1;
      if (event.key === "ArrowDown") moveTo(active >= last ? 0 : active + 1);
      else moveTo(active <= 0 ? last : active - 1);
    }
  }

  let message = "";
  if (searching && !ready) message = "Searching…";
  else if (ready && result.failed) message = "Could not load the list. Change the text to try again.";
  else if (ready && options.length === 0) message = "Nothing found. Check the spelling.";

  return (
    <div>
      <label htmlFor={id} className="block text-sm font-semibold">
        {label}
      </label>
      <div className="relative mt-2">
        <Search aria-hidden className={inputIconClass} />
        <input
          id={id}
          role="combobox"
          aria-expanded={options.length > 0}
          aria-controls={`${id}-list`}
          aria-autocomplete="list"
          aria-activedescendant={options[active] ? `${id}-option-${active}` : undefined}
          aria-invalid={Boolean(error)}
          aria-describedby={`${id}-error`}
          autoComplete="off"
          spellCheck={false}
          placeholder={placeholder}
          value={value ? getLabel(value) : text}
          onChange={(event) => handleType(event.target.value)}
          onFocus={(event) => {
            setOpen(true);
            // Typing over a chosen value should start a new search, not edit its label.
            if (value) event.target.select();
          }}
          onBlur={() => setOpen(false)}
          onKeyDown={handleKeyDown}
          className={`${inputClass} pr-4 text-ellipsis`}
        />
        <div
          className={`absolute inset-x-0 top-full z-10 mt-1.5 overflow-hidden rounded-xl border border-line bg-white shadow-lg shadow-charcoal/10 ${
            message || options.length > 0 ? "" : "hidden"
          }`}
        >
          <p role="status" className="px-4 py-3 text-sm empty:hidden">
            {message}
          </p>
          <ul
            id={`${id}-list`}
            role="listbox"
            aria-label={label}
            className="max-h-72 overflow-y-auto overscroll-contain empty:hidden"
          >
            {options.map((option, index) => (
              <li
                key={getKey(option)}
                id={`${id}-option-${index}`}
                role="option"
                aria-selected={index === active}
                // Keeps the focus in the field, otherwise blur closes the list before the click.
                onMouseDown={(event) => event.preventDefault()}
                onClick={() => select(option)}
                className={`cursor-pointer px-4 py-2.5 text-sm ${
                  index === active ? "bg-mint" : "hover:bg-ivory"
                }`}
              >
                {renderOption(option)}
              </li>
            ))}
          </ul>
        </div>
      </div>
      <FieldError id={`${id}-error`} message={error} />
    </div>
  );
}
