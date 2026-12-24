"use client";

import { Search } from "lucide-react";
import { type FormEvent, useId, useState } from "react";
import { buttonClass } from "./button";
import { inputClass, inputIconClass } from "./fields";

type SearchFormProps = { label: string; hint: string; onSearch: (text: string) => void };

export function SearchForm({ label, hint, onSearch }: SearchFormProps) {
  const id = useId();
  const [text, setText] = useState("");
  const [applied, setApplied] = useState("");

  function apply(value: string) {
    setApplied(value);
    onSearch(value);
  }

  function submit(event: FormEvent) {
    event.preventDefault();
    apply(text);
  }

  function handleType(value: string) {
    setText(value);
    // An emptied field shows the whole list again without one more press on Search.
    if (!value && applied) apply("");
  }

  return (
    <form role="search" onSubmit={submit} className="mt-4">
      <label htmlFor={id} className="block text-sm font-semibold">
        {label}
      </label>
      <div className="mt-2 flex flex-col gap-3 sm:flex-row">
        <div className="grow">
          <div className="relative">
            <Search aria-hidden className={inputIconClass} />
            <input
              id={id}
              type="search"
              autoComplete="off"
              spellCheck={false}
              maxLength={100}
              aria-describedby={`${id}-hint`}
              value={text}
              onChange={(event) => handleType(event.target.value)}
              className={`${inputClass} pr-4`}
            />
          </div>
          <p id={`${id}-hint`} className="mt-1.5 text-xs text-muted">
            {hint}
          </p>
        </div>
        <button type="submit" className={`h-12 sm:min-w-32 ${buttonClass("primary")}`}>
          Search
        </button>
      </div>
    </form>
  );
}
