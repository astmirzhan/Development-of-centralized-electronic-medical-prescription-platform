import type { Metadata } from "next";
import Link from "next/link";
import { buttonClass } from "@/components/button";
import { Header } from "@/components/header";

export const metadata: Metadata = { title: "Page Not Found" };

export default function NotFoundPage() {
  return (
    <>
      <Header />
      <main className="mx-auto max-w-3xl px-6 py-14">
        <h1 className="text-2xl font-bold tracking-tight">Page not found</h1>
        <p className="mt-2 text-sm">Check the address or go back to your dashboard.</p>
        <Link href="/" className={`mt-6 ${buttonClass("primary")}`}>
          Go to My Dashboard
        </Link>
      </main>
    </>
  );
}
