import type { Medicine, MedicineForm } from "@/lib/api/types";
import { checkDose, checkWholeNumber, parseDose } from "@/lib/numbers";

export type BrandLine = {
  id: number;
  tradeName: string;
  manufacturer: string;
  country: string;
  regNumber: string;
};

// Numbers stay strings while the user types, so an empty field is not read as zero.
export type FormLine = {
  id: number;
  formType: string;
  dose: string;
  unit: string;
  packageQuantity: string;
  brands: BrandLine[];
};

/** A form from the catalogue. Its "brands" are only the new ones: a saved brand cannot be changed. */
export type SavedFormLine = FormLine & { saved: MedicineForm; active: boolean; editing: boolean };

export type MedicineDraft = {
  nameEn: string;
  nameRu: string;
  nameKz: string;
  atcCode: string;
  prescriptionRequired: boolean;
  antibiotic: boolean;
  narcotic: boolean;
  active: boolean;
  savedForms: SavedFormLine[];
  newForms: FormLine[];
};

type Errors<T> = Partial<Record<keyof T, string>>;
export type BrandErrors = Errors<BrandLine>;
export type FormErrors = Omit<Errors<FormLine>, "brands"> & { brands: BrandErrors[] };
export type MedicineErrors = Omit<Errors<MedicineDraft>, "savedForms" | "newForms"> & {
  savedForms: FormErrors[];
  newForms: FormErrors[];
};

const MAX_PACKAGE_QUANTITY = 10_000;

export function nextId(lines: { id: number }[]) {
  return Math.max(0, ...lines.map(({ id }) => id)) + 1;
}

export function emptyForm(id: number): FormLine {
  return { id, formType: "", dose: "", unit: "", packageQuantity: "", brands: [] };
}

export function emptyBrand(id: number): BrandLine {
  return { id, tradeName: "", manufacturer: "", country: "", regNumber: "" };
}

export function toSavedLine(form: MedicineForm, id: number): SavedFormLine {
  return {
    id,
    formType: form.form_type,
    dose: String(form.dosage_value),
    unit: form.dosage_unit,
    packageQuantity: String(form.package_quantity),
    brands: [],
    saved: form,
    active: form.is_active,
    editing: false,
  };
}

export function toDraft(medicine?: Medicine): MedicineDraft {
  return {
    nameEn: medicine?.inn_name_en ?? "",
    nameRu: medicine?.inn_name_ru ?? "",
    nameKz: medicine?.inn_name_kz ?? "",
    atcCode: medicine?.atc_code ?? "",
    prescriptionRequired: medicine?.is_prescription_required ?? true,
    antibiotic: medicine?.is_antibiotic ?? false,
    narcotic: medicine?.is_narcotic ?? false,
    active: medicine?.is_active ?? true,
    savedForms: medicine?.forms.map(toSavedLine) ?? [],
    // Without a form a doctor cannot choose the medicine, so a new one starts with it.
    newForms: medicine ? [] : [emptyForm(1)],
  };
}

function formKey(type: string, dose: number, unit: string, quantity: number) {
  return [type.trim().toLowerCase(), dose, unit.trim().toLowerCase(), quantity].join("|");
}

function lineKey(line: FormLine) {
  return formKey(line.formType, parseDose(line.dose), line.unit, Number(line.packageQuantity));
}

function required(value: string, message: string) {
  return value.trim() ? undefined : message;
}

function checkForm(line: FormLine, takenKeys: string[]): FormErrors {
  return {
    formType:
      required(line.formType, "Enter the form.") ??
      (takenKeys.includes(lineKey(line)) ? "This medicine already has the same form." : undefined),
    dose: checkDose(line.dose),
    unit: required(line.unit, "Enter the unit."),
    packageQuantity: checkWholeNumber(
      line.packageQuantity,
      MAX_PACKAGE_QUANTITY,
      "Enter the quantity.",
    ),
    brands: line.brands.map((brand) => ({
      tradeName: required(brand.tradeName, "Enter the trade name."),
      manufacturer: required(brand.manufacturer, "Enter the manufacturer."),
      country: required(brand.country, "Enter the country."),
      regNumber: required(brand.regNumber, "Enter the registration number."),
    })),
  };
}

const NO_FORM_ERRORS: FormErrors = { brands: [] };

export function checkMedicine(draft: MedicineDraft): MedicineErrors {
  const savedKeys = draft.savedForms.map(lineKey);
  const atcCode = draft.atcCode.trim();
  return {
    nameEn: required(draft.nameEn, "Enter the name in English."),
    nameRu: required(draft.nameRu, "Enter the name in Russian."),
    nameKz: required(draft.nameKz, "Enter the name in Kazakh."),
    atcCode:
      !atcCode || /^[A-Z]\d{2}[A-Z]{2}\d{2}$/i.test(atcCode)
        ? undefined
        : "Enter a code like J01CA04 or leave it empty.",
    savedForms: draft.savedForms.map((line, index) =>
      line.editing ? checkForm(line, savedKeys.filter((_, other) => other !== index)) : NO_FORM_ERRORS,
    ),
    newForms: draft.newForms.map((line, index) =>
      checkForm(line, [...savedKeys, ...draft.newForms.slice(0, index).map(lineKey)]),
    ),
  };
}

export function hasErrors({ savedForms, newForms, ...fields }: MedicineErrors) {
  const hasMessage = (errors: object) =>
    Object.values(errors).some((error) => typeof error === "string");
  return (
    hasMessage(fields) ||
    [...savedForms, ...newForms].some((form) => hasMessage(form) || form.brands.some(hasMessage))
  );
}

function toBrandRequest(brand: BrandLine) {
  return {
    trade_name: brand.tradeName.trim(),
    manufacturer: brand.manufacturer.trim(),
    country: brand.country.trim(),
    reg_number: brand.regNumber.trim(),
  };
}

function toFormValues(line: FormLine) {
  return {
    form_type: line.formType.trim(),
    dosage_value: parseDose(line.dose),
    dosage_unit: line.unit.trim(),
    package_quantity: Number(line.packageQuantity),
  };
}

function toMedicineValues(draft: MedicineDraft) {
  return {
    inn_name_en: draft.nameEn.trim(),
    inn_name_ru: draft.nameRu.trim(),
    inn_name_kz: draft.nameKz.trim(),
    atc_code: draft.atcCode.trim().toUpperCase(),
    is_prescription_required: draft.prescriptionRequired,
    is_antibiotic: draft.antibiotic,
    is_narcotic: draft.narcotic,
  };
}

function toNewForms(draft: MedicineDraft) {
  return draft.newForms.map((line) => ({
    ...toFormValues(line),
    brands: line.brands.map(toBrandRequest),
  }));
}

/** Signed prescriptions refer to the form, so these changes are more than a correction of text. */
export function changesMeaning({ saved, ...line }: SavedFormLine) {
  const next = toFormValues(line);
  return (
    next.form_type !== saved.form_type ||
    next.dosage_value !== saved.dosage_value ||
    next.dosage_unit !== saved.dosage_unit
  );
}

function isChanged(line: SavedFormLine) {
  return (
    line.active !== line.saved.is_active ||
    line.brands.length > 0 ||
    changesMeaning(line) ||
    Number(line.packageQuantity) !== line.saved.package_quantity
  );
}

/** Body for POST /admin/medications. Expects a draft that passed checkMedicine(). */
export function toCreateRequest(draft: MedicineDraft) {
  return { ...toMedicineValues(draft), forms: toNewForms(draft) };
}

/** Body for PATCH /admin/medications/{id}. Forms without changes are left out. */
export function toUpdateRequest(draft: MedicineDraft) {
  return {
    ...toMedicineValues(draft),
    is_active: draft.active,
    add_forms: toNewForms(draft),
    update_forms: draft.savedForms.filter(isChanged).map((line) => ({
      id: line.saved.id,
      ...toFormValues(line),
      is_active: line.active,
      add_brands: line.brands.map(toBrandRequest),
    })),
  };
}
