"use client";

import { CircleCheck, Search, UserPlus } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { type FormEvent, useEffect, useState } from "react";
import { buttonClass } from "@/components/button";
import { inputClass, inputIconClass } from "@/components/fields";
import { FilterLinks } from "@/components/filter-links";
import { Pagination } from "@/components/pagination";
import { api, ApiRequestError } from "@/lib/api/client";
import type { AdminUserList, Role } from "@/lib/api/types";
import { normalizeSearch, PAGE_SIZE, ROLE_FILTERS, usersApiPath, usersHref } from "./filters";
import { RolesDialog, StatusDialog, type UserAction } from "./user-dialogs";
import { UserTable } from "./user-table";

type Result = { path: string; list?: AdminUserList; error?: string };

type UserListProps = { currentUserId: string; role?: Role; page: number };

export function UserList({ currentUserId, role, page }: UserListProps) {
  const router = useRouter();
  const [text, setText] = useState("");
  const [search, setSearch] = useState("");
  const [result, setResult] = useState<Result>();
  const [attempt, setAttempt] = useState(0);
  const [action, setAction] = useState<UserAction>();
  const [notice, setNotice] = useState<string>();

  const path = usersApiPath(role, search, page);
  const loading = result?.path !== path;
  const error = loading ? undefined : result.error;
  const list = result?.list;

  useEffect(() => {
    const controller = new AbortController();
    const { signal } = controller;
    api
      .get<AdminUserList>(path, signal)
      .then(
        (loaded): Result => ({ path, list: loaded }),
        (cause): Result => ({ path, error: loadErrorMessage(cause) }),
      )
      .then((next) => {
        // A slow answer to an old search must not replace the newer one.
        if (!signal.aborted) setResult(next);
      });
    return () => controller.abort();
  }, [path, attempt]);

  function applySearch(value: string) {
    setSearch(normalizeSearch(value));
    if (page > 1) router.push(usersHref(role));
  }

  function submit(event: FormEvent) {
    event.preventDefault();
    applySearch(text);
  }

  function handleType(value: string) {
    setText(value);
    // An emptied field shows everyone again without one more press on Search.
    if (!value && search) applySearch("");
  }

  function retry() {
    setResult(undefined);
    setAttempt((current) => current + 1);
  }

  function openAction(next: UserAction) {
    setNotice(undefined);
    setAction(next);
  }

  function showSaved(message: string) {
    setNotice(message);
    // Loads the list again: after a role change the user may not fit the filter.
    setAttempt((current) => current + 1);
  }

  let status = "";
  if (loading) status = "Loading…";
  else if (list) status = `${list.total} ${list.total === 1 ? "user" : "users"} found`;

  return (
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

      <form role="search" onSubmit={submit} className="mt-4">
        <label htmlFor="user-search" className="text-sm font-semibold">
          Search users
        </label>
        <div className="mt-2 flex flex-col gap-3 sm:flex-row">
          <div className="grow">
            <div className="relative">
              <Search aria-hidden className={inputIconClass} />
              <input
                id="user-search"
                type="search"
                autoComplete="off"
                spellCheck={false}
                maxLength={100}
                aria-describedby="user-search-hint"
                value={text}
                onChange={(event) => handleType(event.target.value)}
                className={`${inputClass} pr-4`}
              />
            </div>
            <p id="user-search-hint" className="mt-1.5 text-xs text-muted">
              First name or last name, IIN, phone or email.
            </p>
          </div>
          <button type="submit" className={`h-12 sm:min-w-32 ${buttonClass("primary")}`}>
            Search
          </button>
        </div>
      </form>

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

      <div role="status">
        {notice && (
          <p className="mt-3 flex items-center gap-2 rounded-xl border border-sage/20 bg-mint px-4 py-3 text-sm font-semibold text-sage-deep">
            <CircleCheck aria-hidden className="size-4 shrink-0" />
            <span className="min-w-0 wrap-break-word">{notice}</span>
          </p>
        )}
      </div>

      {error && (
        <div role="alert" className="mt-5 text-sm">
          <p className="text-danger">{error}</p>
          <button type="button" onClick={retry} className={`mt-4 ${buttonClass("secondary")}`}>
            Try Again
          </button>
        </div>
      )}

      {/* The previous rows stay while the next ones load, so the page does not jump. */}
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
  );
}

function loadErrorMessage(cause: unknown) {
  if (cause instanceof ApiRequestError && cause.status === 403) {
    // The token keeps the roles from the moment it was issued.
    return "Your roles have changed. Sign out and sign in again.";
  }
  return "Could not load the users. Check your connection.";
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
