"use client";

import { UserPlus } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { buttonClass } from "@/components/button";
import { FilterLinks } from "@/components/filter-links";
import { LoadError, SavedNotice } from "@/components/notice";
import { Pagination } from "@/components/pagination";
import { SearchForm } from "@/components/search-form";
import type { AdminUserList, Role } from "@/lib/api/types";
import { useApi } from "@/lib/api/use-api";
import { normalizeSearch } from "@/lib/user-search";
import { PAGE_SIZE, ROLE_FILTERS, usersApiPath, usersHref } from "./filters";
import { Stats } from "./stats";
import { RolesDialog, StatusDialog, type UserAction } from "./user-dialogs";
import { UserTable } from "./user-table";

type UserListProps = { currentUserId: string; role?: Role; page: number };

export function UserList({ currentUserId, role, page }: UserListProps) {
  const router = useRouter();
  const [search, setSearch] = useState("");
  const [action, setAction] = useState<UserAction>();
  const [notice, setNotice] = useState<string>();
  const [changes, setChanges] = useState(0);
  const {
    data: list,
    error,
    loading,
    reload,
  } = useApi<AdminUserList>(usersApiPath(role, search, page), changes);

  function applySearch(text: string) {
    setSearch(normalizeSearch(text));
    if (page > 1) router.push(usersHref(role));
  }

  function openAction(next: UserAction) {
    setNotice(undefined);
    setAction(next);
  }

  function showSaved(message: string) {
    setNotice(message);
    // Loads the list and the numbers again: the user may not fit the filter any more.
    setChanges((current) => current + 1);
  }

  let status = "";
  if (loading) status = "Loading…";
  else if (list) status = `${list.total} ${list.total === 1 ? "user" : "users"} found`;

  return (
    <>
      <Stats version={changes} />
      <section
        aria-labelledby="users-title"
        className="rounded-2xl border border-line bg-white p-5 sm:p-6"
      >
        <div className="flex items-center justify-between gap-4">
          <h2 id="users-title" className="text-lg font-bold">
            Users
          </h2>
          <Link href="/admin/users/new" className={buttonClass("secondary")}>
            <UserPlus aria-hidden className="size-4" />
            Add User
          </Link>
        </div>

        <SearchForm
          label="Search users"
          hint="First name or last name, IIN, phone or email."
          onSearch={applySearch}
        />

        <FilterLinks
          label="Filter by role"
          options={ROLE_FILTERS.map((filter) => ({
            label: filter.label,
            href: usersHref(filter.role),
            selected: filter.role === role,
          }))}
        />

        <p role="status" className="mt-5 text-sm tabular-nums text-muted empty:hidden">
          {status}
        </p>

        <SavedNotice message={notice} />
        {error && <LoadError message={error} onRetry={reload} />}

        {list && (
          <div aria-busy={loading} className={loading ? "opacity-60" : undefined}>
            {list.users.length > 0 ? (
              <>
                <UserTable
                  users={list.users}
                  currentUserId={currentUserId}
                  onAction={openAction}
                />
                <Pagination
                  page={page}
                  pageCount={Math.ceil(list.total / PAGE_SIZE)}
                  hrefFor={(target) => usersHref(role, target)}
                />
              </>
            ) : (
              !loading && <EmptyResult total={list.total} role={role} search={search} />
            )}
          </div>
        )}

        {action?.type === "status" && (
          <StatusDialog
            user={action.user}
            onSaved={showSaved}
            onClosed={() => setAction(undefined)}
          />
        )}
        {action?.type === "roles" && (
          <RolesDialog user={action.user} onSaved={showSaved} onClosed={() => setAction(undefined)} />
        )}
      </section>
    </>
  );
}

type EmptyResultProps = { total: number; role?: Role; search: string };

function EmptyResult({ total, role, search }: EmptyResultProps) {
  if (total > 0) {
    return (
      <p className="mt-3 text-sm">
        This page is empty.{" "}
        <Link href={usersHref(role)} className="font-semibold text-sage-deep underline">
          Go to the first page
        </Link>
      </p>
    );
  }
  return (
    <p className="mt-3 text-sm">
      {search
        ? "Check the spelling, search by one word, or choose another role."
        : "Nobody has this role yet."}
    </p>
  );
}
