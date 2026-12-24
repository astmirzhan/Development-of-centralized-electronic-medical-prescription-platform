"use client";

import { Plus } from "lucide-react";
import { useRef, useState } from "react";
import { buttonClass } from "@/components/button";
import { LoadError, SavedNotice } from "@/components/notice";
import { SearchForm } from "@/components/search-form";
import type { CatalogResponse, Medicine } from "@/lib/api/types";
import { useApi } from "@/lib/api/use-api";
import { MedicineForm } from "./medicine-form";
import { MedicineTable } from "./medicine-table";

// The most the API returns. It has no pages and no total, only a search.
const LIMIT = 100;

export function MedicineCatalogue() {
  const [search, setSearch] = useState("");
  const [editing, setEditing] = useState<Medicine | "new">();
  const [notice, setNotice] = useState<string>();
  const titleRef = useRef<HTMLHeadingElement>(null);

  const query = new URLSearchParams({ limit: String(LIMIT) });
  if (search) query.set("q", search);
  const { data, error, loading, reload } = useApi<CatalogResponse<Medicine>>(
    `/catalogs/medications?${query}`,
  );

  function open(medicine: Medicine | "new") {
    setNotice(undefined);
    setEditing(medicine);
    window.scrollTo({ top: 0 });
  }

  function close(savedMessage?: string) {
    setEditing(undefined);
    if (savedMessage) {
      setNotice(savedMessage);
      reload();
    }
    requestAnimationFrame(() => {
      titleRef.current?.focus({ preventScroll: true });
      window.scrollTo({ top: 0 });
    });
  }

  let status = "";
  if (loading) status = "Loading…";
  else if (data && data.count >= LIMIT) status = `First ${LIMIT} shown. Use the search to find others.`;
  else if (data) status = `${data.count} ${data.count === 1 ? "medicine" : "medicines"} found`;

  return (
    <>
      {editing && (
        <MedicineForm medicine={editing === "new" ? undefined : editing} onClose={close} />
      )}
      {/* Hidden, not removed: the search text has to survive editing. */}
      <section
        hidden={Boolean(editing)}
        aria-labelledby="medicines-title"
        className="rounded-2xl border border-line bg-white p-5 sm:p-6"
      >
        <div className="flex items-center justify-between gap-4">
          <h2
            ref={titleRef}
            id="medicines-title"
            tabIndex={-1}
            className="text-lg font-bold outline-none"
          >
            Medicine Catalogue
          </h2>
          <button type="button" onClick={() => open("new")} className={buttonClass("secondary")}>
            <Plus aria-hidden className="size-4" />
            Add Medicine
          </button>
        </div>
        <SearchForm
          label="Search medicines"
          hint="INN in any language, brand or ATC code."
          onSearch={(text) => setSearch(text.trim())}
        />
        <p role="status" className="mt-5 text-sm tabular-nums text-muted empty:hidden">
          {status}
        </p>
        <SavedNotice message={notice} />
        {error && <LoadError message={error} onRetry={reload} />}
        {data && (
          <div aria-busy={loading} className={loading ? "opacity-60" : undefined}>
            {data.items.length > 0 ? (
              <MedicineTable medicines={data.items} onEdit={open} />
            ) : (
              !loading && (
                <p className="mt-3 text-sm">Check the spelling or add this medicine.</p>
              )
            )}
          </div>
        )}
      </section>
    </>
  );
}
