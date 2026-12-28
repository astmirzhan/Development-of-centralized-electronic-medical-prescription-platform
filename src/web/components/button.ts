const base =
  "inline-flex items-center justify-center gap-2 whitespace-nowrap rounded-xl py-2.5 text-sm font-semibold transition-colors disabled:cursor-not-allowed disabled:opacity-60";

const variants = {
  primary: `${base} px-5 bg-sage text-white hover:bg-sage-deep active:bg-sage-deep`,
  secondary: `${base} px-5 border border-line bg-white hover:bg-ivory active:bg-mint`,
  /** For a row of a table. */
  compact: `${base} border border-line bg-white px-3 hover:bg-ivory active:bg-mint`,
  danger: `${base} px-5 bg-danger text-white hover:bg-danger/90 active:bg-danger/90`,
};

export function buttonClass(variant: keyof typeof variants) {
  return variants[variant];
}
