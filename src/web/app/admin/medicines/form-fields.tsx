import { Plus, Trash2 } from "lucide-react";
import { useRef } from "react";
import { buttonClass } from "@/components/button";
import { TextField } from "@/components/fields";
import {
  type BrandErrors,
  type BrandLine,
  emptyBrand,
  type FormErrors,
  type FormLine,
  nextId,
} from "./medicine-draft";

type FormFieldsProps = {
  title: string;
  line: FormLine;
  errors?: FormErrors;
  onChange: (line: FormLine) => void;
  onRemove?: () => void;
};

export function FormFields({ onRemove, ...props }: FormFieldsProps) {
  return (
    <fieldset className="border-t border-line pt-4">
      <legend className="sr-only">{props.title}</legend>
      <LineTitle title={props.title} onRemove={onRemove} />
      <FormInputs {...props} />
    </fieldset>
  );
}

export function FormInputs({ title, line, errors, onChange }: Omit<FormFieldsProps, "onRemove">) {
  const addButtonRef = useRef<HTMLButtonElement>(null);
  const update = (changes: Partial<FormLine>) => onChange({ ...line, ...changes });

  function updateBrand(next: BrandLine) {
    update({ brands: line.brands.map((brand) => (brand.id === next.id ? next : brand)) });
  }

  function removeBrand(id: number) {
    update({ brands: line.brands.filter((brand) => brand.id !== id) });
    // The pressed button disappears, and keyboard focus would go with it.
    addButtonRef.current?.focus({ preventScroll: true });
  }

  return (
    <>
      <div className="mt-2 grid gap-5 sm:grid-cols-2 lg:grid-cols-4">
        <TextField
          label="Form"
          list="form-types"
          maxLength={100}
          value={line.formType}
          onChange={(formType) => update({ formType })}
          error={errors?.formType}
        />
        <TextField
          label="Dose"
          inputMode="decimal"
          value={line.dose}
          onChange={(dose) => update({ dose })}
          error={errors?.dose}
        />
        <TextField
          label="Unit"
          list="dose-units"
          maxLength={50}
          value={line.unit}
          onChange={(unit) => update({ unit })}
          error={errors?.unit}
        />
        <TextField
          label="Quantity in a pack"
          inputMode="numeric"
          value={line.packageQuantity}
          onChange={(packageQuantity) => update({ packageQuantity })}
          error={errors?.packageQuantity}
        />
      </div>
      {line.brands.map((brand, index) => (
        <BrandFields
          key={brand.id}
          title={`${title}, Brand ${index + 1}`}
          brand={brand}
          errors={errors?.brands[index]}
          onChange={updateBrand}
          onRemove={() => removeBrand(brand.id)}
        />
      ))}
      <button
        ref={addButtonRef}
        type="button"
        onClick={() => update({ brands: [...line.brands, emptyBrand(nextId(line.brands))] })}
        aria-label={`Add Brand to ${title}`}
        className={`mt-4 ${buttonClass("compact")}`}
      >
        <Plus aria-hidden className="size-4" />
        Add Brand
      </button>
    </>
  );
}

type BrandFieldsProps = {
  title: string;
  brand: BrandLine;
  errors?: BrandErrors;
  onChange: (brand: BrandLine) => void;
  onRemove: () => void;
};

function BrandFields({ title, brand, errors, onChange, onRemove }: BrandFieldsProps) {
  const update = (changes: Partial<BrandLine>) => onChange({ ...brand, ...changes });
  return (
    <fieldset className="mt-4">
      <legend className="sr-only">{title}</legend>
      <LineTitle title={title} onRemove={onRemove} />
      <div className="mt-2 grid gap-5 sm:grid-cols-2 lg:grid-cols-4">
        <TextField
          label="Trade name"
          maxLength={255}
          value={brand.tradeName}
          onChange={(tradeName) => update({ tradeName })}
          error={errors?.tradeName}
        />
        <TextField
          label="Manufacturer"
          maxLength={255}
          value={brand.manufacturer}
          onChange={(manufacturer) => update({ manufacturer })}
          error={errors?.manufacturer}
        />
        <TextField
          label="Country"
          maxLength={100}
          value={brand.country}
          onChange={(country) => update({ country })}
          error={errors?.country}
        />
        <TextField
          label="Registration number"
          maxLength={100}
          spellCheck={false}
          value={brand.regNumber}
          onChange={(regNumber) => update({ regNumber })}
          error={errors?.regNumber}
        />
      </div>
    </fieldset>
  );
}

function LineTitle({ title, onRemove }: { title: string; onRemove?: () => void }) {
  return (
    <div className="flex min-h-11 items-center justify-between">
      <h4 className="text-sm font-bold">{title}</h4>
      {onRemove && (
        <button
          type="button"
          onClick={onRemove}
          aria-label={`Remove ${title}`}
          className="-mr-3 flex h-11 items-center gap-2 rounded-xl px-3 text-sm font-semibold text-danger transition-colors hover:bg-danger-soft"
        >
          <Trash2 aria-hidden className="size-4" />
          Remove
        </button>
      )}
    </div>
  );
}
