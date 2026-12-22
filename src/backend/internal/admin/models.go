// Package admin implements platform administration APIs for audit-log querying and
// verification, user lifecycle/role management, and medication catalog maintenance.
package admin

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
)

// Domain errors returned by administrative operations.
var (
	ErrUserNotFound       = errors.New("user not found")
	ErrMedicationNotFound = errors.New("medication not found")
	ErrDuplicateUser      = errors.New("user with the provided IIN, phone, or email already exists")
	ErrInvalidAdminInput  = errors.New("invalid administrative request payload")
	ErrUnknownRole        = errors.New("one or more specified roles do not exist")
)

// AuditLogFilter narrows GET /api/v1/admin/audit-logs queries.
type AuditLogFilter struct {
	Action     string
	ActorID    *uuid.UUID
	EntityType string
	From       *time.Time
	To         *time.Time
	Limit      int
	Offset     int
}

// AuditLogDTO represents a single immutable entry in audit_logs.
type AuditLogDTO struct {
	ID             int64           `json:"id"`
	PrevRecordHash string          `json:"prev_record_hash,omitempty"`
	RecordHash     string          `json:"record_hash"`
	ActorID        *uuid.UUID      `json:"actor_id,omitempty"`
	ActorIIN       string          `json:"actor_iin,omitempty"`
	ActorName      string          `json:"actor_name,omitempty"`
	Action         string          `json:"action"`
	EntityType     string          `json:"entity_type"`
	EntityID       *uuid.UUID      `json:"entity_id,omitempty"`
	Payload        json.RawMessage `json:"payload,omitempty"`
	IPAddress      string          `json:"ip_address,omitempty"`
	UserAgent      string          `json:"user_agent,omitempty"`
	CreatedAt      time.Time       `json:"created_at"`
}

// AuditLogListResponse wraps paginated audit-log records.
type AuditLogListResponse struct {
	Total  int           `json:"total"`
	Limit  int           `json:"limit"`
	Offset int           `json:"offset"`
	Logs   []AuditLogDTO `json:"logs"`
}

// UserFilter filters GET /api/v1/admin/users queries.
type UserFilter struct {
	Role   string
	Query  string
	Limit  int
	Offset int
}

// AdminUserDTO summarizes an account and its assigned RBAC roles.
type AdminUserDTO struct {
	ID         uuid.UUID `json:"id"`
	IIN        string    `json:"iin"`
	Phone      string    `json:"phone"`
	Email      string    `json:"email,omitempty"`
	FirstName  string    `json:"first_name"`
	LastName   string    `json:"last_name"`
	MiddleName string    `json:"middle_name,omitempty"`
	IsActive   bool      `json:"is_active"`
	Roles      []string  `json:"roles"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// UserListResponse wraps paginated administrative user results.
type UserListResponse struct {
	Total  int            `json:"total"`
	Limit  int            `json:"limit"`
	Offset int            `json:"offset"`
	Users  []AdminUserDTO `json:"users"`
}

// CreateUserRequest defines POST /api/v1/admin/users input.
type CreateUserRequest struct {
	IIN        string   `json:"iin"`
	Phone      string   `json:"phone"`
	Email      string   `json:"email,omitempty"`
	Password   string   `json:"password"`
	FirstName  string   `json:"first_name"`
	LastName   string   `json:"last_name"`
	MiddleName string   `json:"middle_name,omitempty"`
	IsActive   *bool    `json:"is_active,omitempty"`
	Roles      []string `json:"roles"`

	DoctorProfile     *DoctorProfileInput     `json:"doctor_profile,omitempty"`
	PharmacistProfile *PharmacistProfileInput `json:"pharmacist_profile,omitempty"`
	PatientProfile    *PatientProfileInput    `json:"patient_profile,omitempty"`
}

// DoctorProfileInput is required when the new user has the doctor role.
type DoctorProfileInput struct {
	LicenseNumber  string `json:"license_number"`
	Specialization string `json:"specialization"`
}

// PharmacistProfileInput is required when the new user has the pharmacist role.
type PharmacistProfileInput struct {
	PharmacyID           uuid.UUID `json:"pharmacy_id"`
	SpecialistCertNumber string    `json:"specialist_cert_number"`
}

// PatientProfileInput is required when the new user has the patient role.
type PatientProfileInput struct {
	DateOfBirth      string `json:"date_of_birth"`
	Gender           string `json:"gender"`
	BloodGroup       string `json:"blood_group,omitempty"`
	EmergencyContact string `json:"emergency_contact,omitempty"`
}

// UpdateUserStatusRequest toggles a user's active status.
type UpdateUserStatusRequest struct {
	IsActive *bool `json:"is_active"`
}

// UpdateUserRolesRequest replaces a user's RBAC roles.
type UpdateUserRolesRequest struct {
	Roles    []string `json:"roles"`
	Verified *bool    `json:"verified,omitempty"`
}

// MedicationBrandInput optionally creates a trade brand alongside a form.
type MedicationBrandInput struct {
	TradeName    string `json:"trade_name"`
	Manufacturer string `json:"manufacturer"`
	Country      string `json:"country"`
	RegNumber    string `json:"reg_number"`
}

// MedicationFormInput optionally creates a dosage form alongside a medication.
type MedicationFormInput struct {
	FormType        string                 `json:"form_type"`
	DosageValue     float64                `json:"dosage_value"`
	DosageUnit      string                 `json:"dosage_unit"`
	PackageQuantity int                    `json:"package_quantity"`
	Brands          []MedicationBrandInput `json:"brands,omitempty"`
}

// CreateMedicationRequest defines POST /api/v1/admin/medications input.
type CreateMedicationRequest struct {
	INNNameRU              string                `json:"inn_name_ru"`
	INNNameKZ              string                `json:"inn_name_kz"`
	INNNameEN              string                `json:"inn_name_en"`
	ATCCode                string                `json:"atc_code,omitempty"`
	IsPrescriptionRequired *bool                 `json:"is_prescription_required,omitempty"`
	IsAntibiotic           bool                  `json:"is_antibiotic"`
	IsNarcotic             bool                  `json:"is_narcotic"`
	Forms                  []MedicationFormInput `json:"forms,omitempty"`
}

// UpdateMedicationRequest defines partial PATCH /api/v1/admin/medications/{id} updates.
type UpdateMedicationRequest struct {
	INNNameRU              *string               `json:"inn_name_ru,omitempty"`
	INNNameKZ              *string               `json:"inn_name_kz,omitempty"`
	INNNameEN              *string               `json:"inn_name_en,omitempty"`
	ATCCode                *string               `json:"atc_code,omitempty"`
	IsPrescriptionRequired *bool                 `json:"is_prescription_required,omitempty"`
	IsAntibiotic           *bool                 `json:"is_antibiotic,omitempty"`
	IsNarcotic             *bool                 `json:"is_narcotic,omitempty"`
	AddForms               []MedicationFormInput `json:"add_forms,omitempty"`
}

// MedicationBrandDTO represents a stored trade brand.
type MedicationBrandDTO struct {
	ID           uuid.UUID `json:"id"`
	TradeName    string    `json:"trade_name"`
	Manufacturer string    `json:"manufacturer"`
	Country      string    `json:"country"`
	RegNumber    string    `json:"reg_number"`
}

// MedicationFormDTO represents a stored dosage form.
type MedicationFormDTO struct {
	ID              uuid.UUID            `json:"id"`
	FormType        string               `json:"form_type"`
	DosageValue     float64              `json:"dosage_value"`
	DosageUnit      string               `json:"dosage_unit"`
	PackageQuantity int                  `json:"package_quantity"`
	Brands          []MedicationBrandDTO `json:"brands"`
}

// MedicationDTO represents a managed INN medicine with its forms and trade brands.
type MedicationDTO struct {
	ID                     uuid.UUID           `json:"id"`
	INNNameRU              string              `json:"inn_name_ru"`
	INNNameKZ              string              `json:"inn_name_kz"`
	INNNameEN              string              `json:"inn_name_en"`
	ATCCode                string              `json:"atc_code,omitempty"`
	IsPrescriptionRequired bool                `json:"is_prescription_required"`
	IsAntibiotic           bool                `json:"is_antibiotic"`
	IsNarcotic             bool                `json:"is_narcotic"`
	CreatedAt              time.Time           `json:"created_at"`
	Forms                  []MedicationFormDTO `json:"forms"`
}
