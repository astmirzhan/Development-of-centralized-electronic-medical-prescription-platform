import { Pencil, Undo2 } from "lucide-react";
import { buttonClass } from "@/components/button";
import { Checkbox } from "@/components/checkbox";
import { FormInputs } from "./form-fields";
import {
  changesMeaning,
  type FormErrors,
  type FormLine,
  type SavedFormLine,
  toSavedLine,
} from "./medicine-draft";
import { formLabel } from "./medicine-table";

type SavedFormProps = {
  line: SavedFormLine;
  errors?: FormErrors;
  onChange: (line: SavedFormLine) => void;
};

/** A form from the catalogue: it can be corrected or hidden, but not deleted. */
export function SavedForm({ line, errors, onChange }: SavedFormProps) {
  const { saved, editing } = line;
  const title = formLabel(saved);

  function toggleEditing() {
    // Closing the fields drops what was typed, but not the choice to hide the form.
    onChange(
      editing
        ? { ...toSavedLine(saved, line.id), active: line.active }
        : { ...line, editing: true },
    );
  }

  return (
    <fieldset className="border-t border-line pt-4">
      <legend className="sr-only">{title}</legend>
      <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-3">
        <div className="min-w-0 text-sm wrap-break-word">
          <h4 className="font-bold">{title}</h4>
          <p className="mt-0.5 text-muted">
            {saved.brands.length > 0
              ? `Brands: ${saved.brands.map(({ trade_name }) => trade_name).join(", ")}`
              : "No brands"}
          </p>
        </div>
        <div className="flex flex-wrap gap-2">
          <Checkbox
            label="Available to doctors"
            checked={line.active}
            onChange={(active) => onChange({ ...line, active })}
          />
          <button
            type="button"
            onClick={toggleEditing}
            aria-label={editing ? `Undo changes in ${title}` : `Edit ${title}`}
            className={`min-h-12 ${buttonClass("compact")}`}
          >
            {editing ? (
              <Undo2 aria-hidden className="size-4" />
            ) : (
              <Pencil aria-hidden className="size-4" />
            )}
            {editing ? "Undo Changes" : "Edit"}
          </button>
        </div>
      </div>
      {editing && (
        <div className="mt-4">
          <FormInputs
            title={title}
            line={line}
            errors={errors}
            onChange={(next: FormLine) => onChange({ ...line, ...next })}
          />
        </div>
      )}
      <div role="status">
        {editing && changesMeaning(line) && (
          <p className="mt-4 rounded-xl border border-warning/20 bg-warning-soft px-4 py-3 text-sm text-warning">
            Signed prescriptions may already use this form. Change it only to fix a mistake. For another
            form or dose, hide this one and add a new one.
          </p>
        )}
      </div>
    </fieldset>
  );
}
