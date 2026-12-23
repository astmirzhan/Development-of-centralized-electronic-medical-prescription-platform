"use client";

import { Search } from "lucide-react";
import { type FormEvent, useEffect, useRef, useState } from "react";
import { buttonClass } from "@/components/button";
import { IinField } from "@/components/fields";
import { IIN_LENGTH } from "@/lib/iin";
import { usePatient } from "./patient-context";

export function PatientSearch() {
  const { chart, searching, error, search } = usePatient();
  const [iin, setIin] = useState(chart?.patient.iin ?? "");
  const [fieldError, setFieldError] = useState<string>();
  const inputRef = useRef<HTMLInputElement>(null);

  // Only with a mouse: on a phone focus opens the keyboard over the page.
  useEffect(() => {
    if (!inputRef.current?.value && window.matchMedia("(pointer: fine)").matches) {
      inputRef.current?.focus({ preventScroll: true });
    }
  }, []);

  function submit(event: FormEvent) {
    event.preventDefault();
    if (searching) return;
    if (iin.length !== IIN_LENGTH) {
      setFieldError("Enter all 12 digits of the IIN.");
      inputRef.current?.focus();
      return;
    }
    setFieldError(undefined);
    search(iin);
  }

  return (
    <section
      aria-labelledby="patient-search-title"
      className="grid gap-5 rounded-2xl border border-sage/20 bg-mint p-5 sm:p-6 lg:grid-cols-[1fr_1.4fr] lg:gap-10"
    >
      <div className={`lg:block lg:self-center ${chart ? "hidden" : ""}`}>
        <h2 id="patient-search-title" className="text-2xl font-bold tracking-tight">
          Find a Patient
        </h2>
        <p className="mt-1 text-sm">Allergies and prescription history by IIN.</p>
      </div>
      <div>
        <form onSubmit={submit} noValidate className="flex flex-col gap-3 sm:flex-row">
          <div className="grow">
            <IinField
              ref={inputRef}
              label="Patient IIN"
              value={iin}
              onChange={setIin}
              error={fieldError}
              autoComplete="off"
            />
          </div>
          <button
            type="submit"
            disabled={searching}
            className={`h-12 sm:mt-7 sm:min-w-32 ${buttonClass("primary")}`}
          >
            {!searching && <Search aria-hidden className="size-4" />}
            {searching ? "Searching…" : "Search"}
          </button>
        </form>
        <p
          role="status"
          className="mt-3 rounded-xl border border-danger/20 bg-danger-soft px-4 py-3 text-sm text-danger empty:hidden"
        >
          {error}
        </p>
      </div>
    </section>
  );
}
