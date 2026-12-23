"use client";

import { buttonClass } from "@/components/button";
import { Header } from "@/components/header";

export default function ErrorPage() {
  return (
    <>
      <Header />
      <main className="mx-auto max-w-3xl px-6 py-14">
        <h1 className="text-2xl font-bold tracking-tight">The service is not responding</h1>
        <p className="mt-2 text-sm">Check your connection and try again in a minute.</p>
        <button
          type="button"
          onClick={() => window.location.reload()}
          className={`mt-6 ${buttonClass("primary")}`}
        >
          Try Again
        </button>
      </main>
    </>
  );
}
