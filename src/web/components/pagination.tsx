import Link from "next/link";
import { buttonClass } from "./button";

type PaginationProps = {
  page: number;
  pageCount: number;
  hrefFor: (page: number) => string;
};

export function Pagination({ page, pageCount, hrefFor }: PaginationProps) {
  if (pageCount <= 1) return null;
  return (
    <nav aria-label="Pages" className="mt-4 flex items-center justify-end gap-4">
      <PageLink href={page > 1 ? hrefFor(page - 1) : undefined}>Previous</PageLink>
      <p className="text-sm tabular-nums">
        Page {page} of {pageCount}
      </p>
      <PageLink href={page < pageCount ? hrefFor(page + 1) : undefined}>Next</PageLink>
    </nav>
  );
}

function PageLink({ href, children }: { href?: string; children: string }) {
  if (!href) {
    return (
      <span aria-disabled className={`${buttonClass("secondary")} pointer-events-none opacity-60`}>
        {children}
      </span>
    );
  }
  return (
    <Link href={href} className={buttonClass("secondary")}>
      {children}
    </Link>
  );
}
