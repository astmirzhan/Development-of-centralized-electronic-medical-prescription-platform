const base =
  "inline-flex items-center justify-center gap-2 whitespace-nowrap rounded-xl px-5 py-2.5 text-sm font-semibold transition-colors disabled:cursor-not-allowed disabled:opacity-60";

const variants = {
  primary: `${base} bg-sage text-white hover:bg-sage-deep active:bg-sage-deep`,
  secondary: `${base} border border-line bg-white hover:bg-ivory active:bg-mint`,
  danger: `${base} bg-danger text-white hover:bg-danger/90 active:bg-danger/90`,
};

export function buttonClass(variant: keyof typeof variants) {
  return variants[variant];
}
