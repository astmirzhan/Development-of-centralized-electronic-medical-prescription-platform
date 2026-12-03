// Package patients provides doctor and admin lookup endpoints for patient profiles,
// allergies, and prescription histories.
package patients

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

// ErrPatientNotFound indicates no patient account matches the supplied IIN.
var ErrPatientNotFound = errors.New("patient not found")

// AllergyDTO summarizes a documented medication allergy for a patient.
type AllergyDTO struct {
	ID                  uuid.UUID `json:"id"`
	MedicineID          uuid.UUID `json:"medicine_id"`
	INNNameRU           string    `json:"inn_name_ru"`
	INNNameEN           string    `json:"inn_name_en"`
	ReactionDescription string    `json:"reaction_description,omitempty"`
	CreatedAt           time.Time `json:"created_at"`
}

// PatientProfileResponse represents GET /api/v1/patients/{iin}.
type PatientProfileResponse struct {
	ID               uuid.UUID    `json:"id"`
	IIN              string       `json:"iin"`
	Phone            string       `json:"phone"`
	Email            string       `json:"email,omitempty"`
	FirstName        string       `json:"first_name"`
	LastName         string       `json:"last_name"`
	MiddleName       string       `json:"middle_name,omitempty"`
	IsActive         bool         `json:"is_active"`
	DateOfBirth      string       `json:"date_of_birth"`
	AgeYears         int          `json:"age_years"`
	Gender           string       `json:"gender"`
	BloodGroup       string       `json:"blood_group,omitempty"`
	EmergencyContact string       `json:"emergency_contact,omitempty"`
	Allergies        []AllergyDTO `json:"allergies"`
}

// HistoryItemDTO summarizes an individual line item within a patient prescription.
type HistoryItemDTO struct {
	ID                 uuid.UUID `json:"id"`
	MedicineFormID     uuid.UUID `json:"medicine_form_id"`
	INNNameRU          string    `json:"inn_name_ru"`
	INNNameEN          string    `json:"inn_name_en"`
	FormType           string    `json:"form_type"`
	DosageValue        float64   `json:"dosage_value"`
	DosageUnit         string    `json:"dosage_unit"`
	Frequency          string    `json:"frequency"`
	DurationDays       int       `json:"duration_days"`
	QuantityPrescribed int       `json:"quantity_prescribed"`
	QuantityDispensed  int       `json:"quantity_dispensed"`
	Status             string    `json:"status"`
	InstructionText    string    `json:"instruction_text,omitempty"`
}

// PrescriptionHistoryEntry represents one prescription in GET /api/v1/patients/{iin}/prescriptions.
type PrescriptionHistoryEntry struct {
	ID                 uuid.UUID        `json:"id"`
	PrescriptionNumber string           `json:"prescription_number"`
	Status             string           `json:"status"`
	ICD10Code          string           `json:"icd10_code"`
	ICD10NameRU        string           `json:"icd10_name_ru"`
	DoctorID           uuid.UUID        `json:"doctor_id"`
	DoctorName         string           `json:"doctor_name"`
	ClinicID           uuid.UUID        `json:"clinic_id"`
	ClinicName         string           `json:"clinic_name"`
	ValidUntil         time.Time        `json:"valid_until"`
	Notes              string           `json:"notes,omitempty"`
	CreatedAt          time.Time        `json:"created_at"`
	Items              []HistoryItemDTO `json:"items"`
}

// PrescriptionHistoryResponse wraps paginated patient prescription history.
type PrescriptionHistoryResponse struct {
	PatientIIN    string                     `json:"patient_iin"`
	PatientID     uuid.UUID                  `json:"patient_id"`
	Total         int                        `json:"total"`
	Limit         int                        `json:"limit"`
	Offset        int                        `json:"offset"`
	Prescriptions []PrescriptionHistoryEntry `json:"prescriptions"`
}
