// Package catalogs provides ICD-10 diagnosis and INN/brand medication autocomplete queries.
package catalogs

import "github.com/google/uuid"

// ICD10Code represents an ICD-10 classification entry.
type ICD10Code struct {
	ID     int    `json:"id"`
	Code   string `json:"code"`
	NameRU string `json:"name_ru"`
	NameKZ string `json:"name_kz"`
}

// MedicationBrand represents a registered commercial trade brand for a medicine form.
type MedicationBrand struct {
	ID           uuid.UUID `json:"id"`
	TradeName    string    `json:"trade_name"`
	Manufacturer string    `json:"manufacturer"`
	Country      string    `json:"country"`
	RegNumber    string    `json:"reg_number"`
}

// MedicationForm represents a concrete dosage form of an INN medication with its brands.
type MedicationForm struct {
	ID              uuid.UUID         `json:"id"`
	MedicineID      uuid.UUID         `json:"medicine_id"`
	FormType        string            `json:"form_type"`
	DosageValue     float64           `json:"dosage_value"`
	DosageUnit      string            `json:"dosage_unit"`
	PackageQuantity int               `json:"package_quantity"`
	IsActive        bool              `json:"is_active"`
	Brands          []MedicationBrand `json:"brands"`
}

// Medication represents an INN medication along with its nested forms and trade brands.
type Medication struct {
	ID                     uuid.UUID        `json:"id"`
	INNNameRU              string           `json:"inn_name_ru"`
	INNNameKZ              string           `json:"inn_name_kz"`
	INNNameEN              string           `json:"inn_name_en"`
	ATCCode                string           `json:"atc_code,omitempty"`
	IsPrescriptionRequired bool             `json:"is_prescription_required"`
	IsAntibiotic           bool             `json:"is_antibiotic"`
	IsNarcotic             bool             `json:"is_narcotic"`
	IsActive               bool             `json:"is_active"`
	Forms                  []MedicationForm `json:"forms"`
}
