import Link from "next/link";

type FilterLinksProps = {
  label: string;
  options: { label: string; href: string; selected: boolean; count?: number }[];
};

export function FilterLinks({ label, options }: FilterLinksProps) {
  return (
    <nav aria-label={label} className="mt-4 flex flex-wrap gap-2">
      {options.map((option) => (
        <Link
          key={option.label}
          href={option.href}
          aria-current={option.selected ? "true" : undefined}
          className={`flex items-center gap-2 rounded-full border px-3.5 py-2 text-sm font-semibold ${
            option.selected
              ? "border-sage bg-sage text-white"
              : "border-line bg-ivory hover:border-sage/40 hover:bg-mint"
          }`}
        >
          {option.label}
          {option.count !== undefined && (
            <span className={`tabular-nums ${option.selected ? "" : "text-muted"}`}>
              {option.count}
            </span>
          )}
        </Link>
      ))}
    </nav>
  );
}
