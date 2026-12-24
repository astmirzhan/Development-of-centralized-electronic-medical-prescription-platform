import { FieldError } from "./fields";

type RadioGroupProps<T extends string> = {
  legend: string;
  name: string;
  options: { value: T; label: string; hint?: string; disabled?: boolean }[];
  value: T | "";
  onChange: (value: T) => void;
  error?: string;
  className?: string;
};

export function RadioGroup<T extends string>({
  legend,
  name,
  options,
  value,
  onChange,
  error,
  className = "sm:grid-cols-2",
}: RadioGroupProps<T>) {
  const errorId = `${name}-error`;
  return (
    <fieldset aria-describedby={errorId}>
      <legend className="text-sm font-semibold">{legend}</legend>
      <div className={`mt-2 grid gap-3 ${className}`}>
        {options.map((option) => (
          <label
            key={option.value}
            className={`flex min-h-12 items-start gap-3 rounded-xl border px-4 py-3 text-sm has-focus-visible:outline-2 has-focus-visible:outline-offset-2 has-focus-visible:outline-sage ${
              error && !option.disabled ? "border-danger" : "border-line has-checked:border-sage has-checked:bg-mint"
            } ${option.disabled ? "bg-ivory" : "cursor-pointer hover:bg-ivory"}`}
          >
            <input
              type="radio"
              name={name}
              value={option.value}
              checked={option.value === value}
              disabled={option.disabled}
              onChange={() => onChange(option.value)}
              // aria-invalid is not allowed on a radio, but the form still has to find it.
              data-invalid={Boolean(error)}
              className="mt-0.5 size-4 shrink-0 outline-none"
            />
            <span>
              <span className="font-semibold">{option.label}</span>
              {option.hint && <span className="mt-0.5 block text-xs text-muted">{option.hint}</span>}
            </span>
          </label>
        ))}
      </div>
      <FieldError id={errorId} message={error} />
    </fieldset>
  );
}
