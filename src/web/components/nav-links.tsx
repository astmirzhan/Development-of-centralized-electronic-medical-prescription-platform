"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";

type NavLinksProps = { links: { href: string; label: string }[] };

export function NavLinks({ links }: NavLinksProps) {
  const pathname = usePathname();
  return (
    <nav aria-label="Main" className="flex flex-wrap gap-1">
      {links.map(({ href, label }) => {
        const current = pathname === href;
        return (
          <Link
            key={href}
            href={href}
            aria-current={current ? "page" : undefined}
            className={`rounded-lg px-4 py-2.5 text-sm font-semibold transition-colors ${
              current ? "bg-mint text-sage-deep" : "text-muted hover:bg-ivory hover:text-charcoal"
            }`}
          >
            {label}
          </Link>
        );
      })}
    </nav>
  );
}
