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
	ErrUserNotFound           = errors.New("user not found")
	ErrMedicationNotFound     = errors.New("medication not found")
	ErrMedicationFormNotFound = errors.New("medication form not found")
	ErrOrganizationNotFound   = errors.New("organization not found")
	ErrDuplicateUser          = errors.New("user with the provided IIN, phone, or email already exists")
	ErrDuplicateMedication    = errors.New("medication with the provided INN name already exists")
	ErrMedicationReferenced   = errors.New("cannot rename INN of a medication referenced by non-draft prescriptions")
	ErrLastActiveAdmin        = errors.New("cannot deactivate yourself or remove the last active admin")
	ErrInvalidAdminInput      = errors.New("invalid administrative request payload")
	ErrUnknownRole            = errors.New("one or more specified roles do not exist")
)

// OrganizationDTO summarizes a clinic or pharmacy organization for admin dropdowns (B-03).
type OrganizationDTO struct {
	ID            uuid.UUID `json:"id"`
	BIN           string    `json:"bin"`
	Name          string    `json:"name"`
	OrgType       string    `json:"org_type"`
	Address       string    `json:"address"`
	Phone         string    `json:"phone,omitempty"`
	LicenseNumber string    `json:"license_number,omitempty"`
	IsVerified    bool      `json:"is_verified"`
}

// OrganizationListResponse wraps GET /api/v1/admin/organizations results.
type OrganizationListResponse struct {
	Total         int               `json:"total"`
	Organizations []OrganizationDTO `json:"organizations"`
}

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

// AdminUserDTO summarizes an account, its assigned RBAC roles, and clinician organization metadata.
type AdminUserDTO struct {
	ID                   uuid.UUID  `json:"id"`
	IIN                  string     `json:"iin"`
	Phone                string     `json:"phone"`
	Email                string     `json:"email,omitempty"`
	FirstName            string     `json:"first_name"`
	LastName             string     `json:"last_name"`
	MiddleName           string     `json:"middle_name,omitempty"`
	IsActive             bool       `json:"is_active"`
	Roles                []string   `json:"roles"`
	OrganizationID       *uuid.UUID `json:"organization_id,omitempty"`
	OrganizationName     string     `json:"organization_name,omitempty"`
	LicenseNumber        string     `json:"license_number,omitempty"`
	Specialization       string     `json:"specialization,omitempty"`
	SpecialistCertNumber string     `json:"specialist_cert_number,omitempty"`
	CreatedAt            time.Time  `json:"created_at"`
	UpdatedAt            time.Time  `json:"updated_at"`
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

// DoctorProfileInput is required when a user has the doctor role (B-02).
type DoctorProfileInput struct {
	ClinicID       uuid.UUID `json:"clinic_id"`
	LicenseNumber  string    `json:"license_number"`
	Specialization string    `json:"specialization"`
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

// UpdateUserRolesRequest replaces a user's RBAC roles and optionally provides missing role profiles (B-23).
type UpdateUserRolesRequest struct {
	Roles             []string                `json:"roles"`
	Verified          *bool                   `json:"verified,omitempty"`
	DoctorProfile     *DoctorProfileInput     `json:"doctor_profile,omitempty"`
	PharmacistProfile *PharmacistProfileInput `json:"pharmacist_profile,omitempty"`
	PatientProfile    *PatientProfileInput    `json:"patient_profile,omitempty"`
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

// UpdateMedicationFormInput updates an existing dosage form, hides/restores it, or adds trade brands (B-27).
type UpdateMedicationFormInput struct {
	ID              uuid.UUID              `json:"id"`
	FormType        *string                `json:"form_type,omitempty"`
	DosageValue     *float64               `json:"dosage_value,omitempty"`
	DosageUnit      *string                `json:"dosage_unit,omitempty"`
	PackageQuantity *int                   `json:"package_quantity,omitempty"`
	IsActive        *bool                  `json:"is_active,omitempty"`
	AddBrands       []MedicationBrandInput `json:"add_brands,omitempty"`
}

// UpdateMedicationRequest defines partial PATCH /api/v1/admin/medications/{id} updates.
type UpdateMedicationRequest struct {
	INNNameRU              *string                     `json:"inn_name_ru,omitempty"`
	INNNameKZ              *string                     `json:"inn_name_kz,omitempty"`
	INNNameEN              *string                     `json:"inn_name_en,omitempty"`
	ATCCode                *string                     `json:"atc_code,omitempty"`
	IsPrescriptionRequired *bool                       `json:"is_prescription_required,omitempty"`
	IsAntibiotic           *bool                       `json:"is_antibiotic,omitempty"`
	IsNarcotic             *bool                       `json:"is_narcotic,omitempty"`
	IsActive               *bool                       `json:"is_active,omitempty"`
	AddForms               []MedicationFormInput       `json:"add_forms,omitempty"`
	UpdateForms            []UpdateMedicationFormInput `json:"update_forms,omitempty"`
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
	IsActive        bool                 `json:"is_active"`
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
	IsActive               bool                `json:"is_active"`
	CreatedAt              time.Time           `json:"created_at"`
	Forms                  []MedicationFormDTO `json:"forms"`
}
