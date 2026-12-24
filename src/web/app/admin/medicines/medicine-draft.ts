import type { Medicine } from "@/lib/api/types";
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

export type MedicineDraft = {
  nameEn: string;
  nameRu: string;
  nameKz: string;
  atcCode: string;
  prescriptionRequired: boolean;
  antibiotic: boolean;
  narcotic: boolean;
  newForms: FormLine[];
};

type Errors<T> = Partial<Record<keyof T, string>>;
export type BrandErrors = Errors<BrandLine>;
export type FormErrors = Omit<Errors<FormLine>, "brands"> & { brands: BrandErrors[] };
export type MedicineErrors = Omit<Errors<MedicineDraft>, "newForms"> & { newForms: FormErrors[] };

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

export function toDraft(medicine?: Medicine): MedicineDraft {
  return {
    nameEn: medicine?.inn_name_en ?? "",
    nameRu: medicine?.inn_name_ru ?? "",
    nameKz: medicine?.inn_name_kz ?? "",
    atcCode: medicine?.atc_code ?? "",
    prescriptionRequired: medicine?.is_prescription_required ?? true,
    antibiotic: medicine?.is_antibiotic ?? false,
    narcotic: medicine?.is_narcotic ?? false,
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

export function checkMedicine(draft: MedicineDraft, medicine?: Medicine): MedicineErrors {
  const savedKeys = (medicine?.forms ?? []).map((form) =>
    formKey(form.form_type, form.dosage_value, form.dosage_unit, form.package_quantity),
  );
  const atcCode = draft.atcCode.trim();
  return {
    nameEn: required(draft.nameEn, "Enter the name in English."),
    nameRu: required(draft.nameRu, "Enter the name in Russian."),
    nameKz: required(draft.nameKz, "Enter the name in Kazakh."),
    atcCode:
      !atcCode || /^[A-Z]\d{2}[A-Z]{2}\d{2}$/i.test(atcCode)
        ? undefined
        : "Enter a code like J01CA04 or leave it empty.",
    newForms: draft.newForms.map((line, index) =>
      checkForm(line, [...savedKeys, ...draft.newForms.slice(0, index).map(lineKey)]),
    ),
  };
}

export function hasErrors({ newForms, ...fields }: MedicineErrors) {
  const hasMessage = (errors: object) =>
    Object.values(errors).some((error) => typeof error === "string");
  return (
    hasMessage(fields) || newForms.some((form) => hasMessage(form) || form.brands.some(hasMessage))
  );
}

/** Body for POST and PATCH. They differ only in the name of the field with forms. */
export function toRequest(draft: MedicineDraft, formsField: "forms" | "add_forms") {
  return {
    inn_name_en: draft.nameEn.trim(),
    inn_name_ru: draft.nameRu.trim(),
    inn_name_kz: draft.nameKz.trim(),
    atc_code: draft.atcCode.trim().toUpperCase(),
    is_prescription_required: draft.prescriptionRequired,
    is_antibiotic: draft.antibiotic,
    is_narcotic: draft.narcotic,
    [formsField]: draft.newForms.map((line) => ({
      form_type: line.formType.trim(),
      dosage_value: parseDose(line.dose),
      dosage_unit: line.unit.trim(),
      package_quantity: Number(line.packageQuantity),
      brands: line.brands.map((brand) => ({
        trade_name: brand.tradeName.trim(),
        manufacturer: brand.manufacturer.trim(),
        country: brand.country.trim(),
        reg_number: brand.regNumber.trim(),
      })),
    })),
  };
}
