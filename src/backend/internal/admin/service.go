package admin

import (
	"context"
	"log/slog"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/xjam-byte/erx-platform/backend/internal/audit"
	"github.com/xjam-byte/erx-platform/backend/internal/auth"
	"golang.org/x/crypto/bcrypt"
)

var (
	phoneStripRe = regexp.MustCompile(`[\s\-()]+`)
	e164PhoneRe  = regexp.MustCompile(`^\+[1-9]\d{9,14}$`)
)

// Service orchestrates administrative audit, user, and medication operations.
type Service struct {
	repo        Repository
	auditLogger *audit.PGLogger
	logger      *slog.Logger
}

// NewService constructs an admin Service.
func NewService(repo Repository, auditLogger *audit.PGLogger, logger *slog.Logger) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{
		repo:        repo,
		auditLogger: auditLogger,
		logger:      logger,
	}
}

// QueryAuditLogs lists immutable audit log records matching filter criteria.
func (s *Service) QueryAuditLogs(ctx context.Context, filter AuditLogFilter) (*AuditLogListResponse, error) {
	if filter.Limit <= 0 {
		filter.Limit = 50
	}
	if filter.Limit > 200 {
		filter.Limit = 200
	}
	if filter.Offset < 0 {
		filter.Offset = 0
	}
	filter.Action = strings.TrimSpace(filter.Action)
	filter.EntityType = strings.TrimSpace(filter.EntityType)
	return s.repo.QueryAuditLogs(ctx, filter)
}

// VerifyAuditChain validates the SHA-256 hash chain across all audit_logs records.
func (s *Service) VerifyAuditChain(ctx context.Context) (*audit.ChainVerificationResult, error) {
	return s.auditLogger.VerifyChain(ctx, s.repo.Pool())
}

// ListOrganizations lists clinics and/or pharmacies for admin user binding (B-03).
func (s *Service) ListOrganizations(ctx context.Context, orgType string) (*OrganizationListResponse, error) {
	norm := strings.ToLower(strings.TrimSpace(orgType))
	if norm != "" && norm != "clinic" && norm != "pharmacy" {
		return nil, ErrInvalidAdminInput
	}
	return s.repo.ListOrganizations(ctx, norm)
}

// ListUsers returns paginated user accounts.
func (s *Service) ListUsers(ctx context.Context, filter UserFilter) (*UserListResponse, error) {
	if filter.Limit <= 0 {
		filter.Limit = 20
	}
	if filter.Limit > 100 {
		filter.Limit = 100
	}
	if filter.Offset < 0 {
		filter.Offset = 0
	}
	filter.Role = strings.TrimSpace(strings.ToLower(filter.Role))
	filter.Query = strings.TrimSpace(filter.Query)
	return s.repo.ListUsers(ctx, filter)
}

// CreateUser provisions a user account with bcrypt password and assigned RBAC roles.
func (s *Service) CreateUser(ctx context.Context, actor auth.ActorContext, req CreateUserRequest) (*AdminUserDTO, error) {
	req.IIN = strings.TrimSpace(req.IIN)
	normalizedPhone, ok := normalizeAndValidatePhone(req.Phone)
	if !ok {
		return nil, ErrInvalidAdminInput
	}
	req.Phone = normalizedPhone
	req.Email = strings.TrimSpace(req.Email)
	req.FirstName = strings.TrimSpace(req.FirstName)
	req.LastName = strings.TrimSpace(req.LastName)
	req.MiddleName = strings.TrimSpace(req.MiddleName)

	if !auth.IsValidIIN(req.IIN) || len(req.Password) < 8 || len(req.Password) > 72 ||
		req.FirstName == "" || req.LastName == "" || len(req.Roles) == 0 {
		return nil, ErrInvalidAdminInput
	}
	if utf8.RuneCountInString(req.FirstName) > 100 || utf8.RuneCountInString(req.LastName) > 100 ||
		utf8.RuneCountInString(req.MiddleName) > 100 || utf8.RuneCountInString(req.Email) > 255 {
		return nil, ErrInvalidAdminInput
	}
	req.Roles = normalizeRoles(req.Roles)
	if len(req.Roles) == 0 {
		return nil, ErrInvalidAdminInput
	}
	if err := validateProfiles(&req); err != nil {
		return nil, err
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}

	userID := uuid.New()
	var created *AdminUserDTO
	err = s.repo.WithTx(ctx, func(tx pgx.Tx) error {
		u, err := s.repo.CreateUserTx(ctx, tx, userID, actor.UserID, req, string(hash))
		if err != nil {
			return err
		}
		if s.auditLogger != nil {
			actorID := actor.UserID
			if err := s.auditLogger.AppendTx(ctx, tx, audit.Entry{
				ActorID:    &actorID,
				Action:     "admin:user_created",
				EntityType: "user",
				EntityID:   &u.ID,
				Payload:    map[string]any{"iin": u.IIN, "roles": u.Roles, "is_active": u.IsActive},
			}); err != nil {
				return err
			}
		}
		created = u
		return nil
	})
	if err != nil {
		return nil, err
	}
	return created, nil
}

// UpdateUserStatus activates or deactivates a user account and audits the change.
func (s *Service) UpdateUserStatus(ctx context.Context, actor auth.ActorContext, targetUserID uuid.UUID, req UpdateUserStatusRequest) (*AdminUserDTO, error) {
	if req.IsActive == nil {
		return nil, ErrInvalidAdminInput
	}
	if !*req.IsActive && targetUserID == actor.UserID {
		return nil, ErrLastActiveAdmin
	}
	var updated *AdminUserDTO
	err := s.repo.WithTx(ctx, func(tx pgx.Tx) error {
		u, err := s.repo.UpdateUserStatusTx(ctx, tx, targetUserID, *req.IsActive)
		if err != nil {
			return err
		}
		if s.auditLogger != nil {
			actorID := actor.UserID
			if err := s.auditLogger.AppendTx(ctx, tx, audit.Entry{
				ActorID:    &actorID,
				Action:     "admin:user_status_updated",
				EntityType: "user",
				EntityID:   &u.ID,
				Payload:    map[string]any{"iin": u.IIN, "is_active": u.IsActive},
			}); err != nil {
				return err
			}
		}
		updated = u
		return nil
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

// UpdateUserRoles replaces a user's RBAC roles and logs admin:user_roles_updated.
func (s *Service) UpdateUserRoles(ctx context.Context, actor auth.ActorContext, targetUserID uuid.UUID, req UpdateUserRolesRequest) (*AdminUserDTO, error) {
	roles := normalizeRoles(req.Roles)
	if len(roles) == 0 {
		return nil, ErrInvalidAdminInput
	}
	req.Roles = roles
	if err := validateOptionalProfiles(&req); err != nil {
		return nil, err
	}
	verified := true
	if req.Verified != nil {
		verified = *req.Verified
	}

	var updated *AdminUserDTO
	err := s.repo.WithTx(ctx, func(tx pgx.Tx) error {
		u, prevRoles, err := s.repo.UpdateUserRolesTx(ctx, tx, targetUserID, actor.UserID, req, verified)
		if err != nil {
			return err
		}
		if s.auditLogger != nil {
			actorID := actor.UserID
			if err := s.auditLogger.AppendTx(ctx, tx, audit.Entry{
				ActorID:    &actorID,
				Action:     "admin:user_roles_updated",
				EntityType: "user",
				EntityID:   &u.ID,
				Payload: map[string]any{
					"iin":            u.IIN,
					"previous_roles": prevRoles,
					"roles":          u.Roles,
					"verified":       verified,
				},
			}); err != nil {
				return err
			}
		}
		updated = u
		return nil
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

// CreateMedication adds a medicine to the INN catalog and logs admin:medication_created.
func (s *Service) CreateMedication(ctx context.Context, actor auth.ActorContext, req CreateMedicationRequest) (*MedicationDTO, error) {
	req.INNNameRU = strings.TrimSpace(req.INNNameRU)
	req.INNNameKZ = strings.TrimSpace(req.INNNameKZ)
	req.INNNameEN = strings.TrimSpace(req.INNNameEN)
	req.ATCCode = strings.TrimSpace(req.ATCCode)
	if req.INNNameRU == "" || req.INNNameKZ == "" || req.INNNameEN == "" {
		return nil, ErrInvalidAdminInput
	}
	if utf8.RuneCountInString(req.INNNameRU) > 255 || utf8.RuneCountInString(req.INNNameKZ) > 255 ||
		utf8.RuneCountInString(req.INNNameEN) > 255 || utf8.RuneCountInString(req.ATCCode) > 20 {
		return nil, ErrInvalidAdminInput
	}
	if !validateFormsInput(req.Forms) {
		return nil, ErrInvalidAdminInput
	}

	medID := uuid.New()
	var created *MedicationDTO
	err := s.repo.WithTx(ctx, func(tx pgx.Tx) error {
		m, err := s.repo.CreateMedicationTx(ctx, tx, medID, req)
		if err != nil {
			return err
		}
		if s.auditLogger != nil {
			actorID := actor.UserID
			if err := s.auditLogger.AppendTx(ctx, tx, audit.Entry{
				ActorID:    &actorID,
				Action:     "admin:medication_created",
				EntityType: "medicine",
				EntityID:   &m.ID,
				Payload:    map[string]any{"inn_name_en": m.INNNameEN, "atc_code": m.ATCCode},
			}); err != nil {
				return err
			}
		}
		created = m
		return nil
	})
	if err != nil {
		return nil, err
	}
	return created, nil
}

// UpdateMedication patches an existing INN medicine and logs admin:medication_updated.
func (s *Service) UpdateMedication(ctx context.Context, actor auth.ActorContext, medID uuid.UUID, req UpdateMedicationRequest) (*MedicationDTO, error) {
	if err := validateOptionalMedString(&req.INNNameRU, true, 255); err != nil {
		return nil, err
	}
	if err := validateOptionalMedString(&req.INNNameKZ, true, 255); err != nil {
		return nil, err
	}
	if err := validateOptionalMedString(&req.INNNameEN, true, 255); err != nil {
		return nil, err
	}
	if err := validateOptionalMedString(&req.ATCCode, false, 20); err != nil {
		return nil, err
	}
	if !validateFormsInput(req.AddForms) || !validateUpdateFormsInput(req.UpdateForms) {
		return nil, ErrInvalidAdminInput
	}

	var updated *MedicationDTO
	err := s.repo.WithTx(ctx, func(tx pgx.Tx) error {
		m, err := s.repo.UpdateMedicationTx(ctx, tx, medID, req)
		if err != nil {
			return err
		}
		if s.auditLogger != nil {
			actorID := actor.UserID
			if err := s.auditLogger.AppendTx(ctx, tx, audit.Entry{
				ActorID:    &actorID,
				Action:     "admin:medication_updated",
				EntityType: "medicine",
				EntityID:   &m.ID,
				Payload:    map[string]any{"inn_name_en": m.INNNameEN, "is_antibiotic": m.IsAntibiotic, "is_narcotic": m.IsNarcotic, "is_active": m.IsActive},
			}); err != nil {
				return err
			}
		}
		updated = m
		return nil
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

func normalizeAndValidatePhone(raw string) (string, bool) {
	cleaned := phoneStripRe.ReplaceAllString(strings.TrimSpace(raw), "")
	if strings.HasPrefix(cleaned, "8") && len(cleaned) == 11 {
		cleaned = "+7" + cleaned[1:]
	}
	if !e164PhoneRe.MatchString(cleaned) {
		return "", false
	}
	return cleaned, true
}

func validateOptionalMedString(ptr **string, required bool, maxLen int) error {
	if *ptr == nil {
		return nil
	}
	trimmed := strings.TrimSpace(**ptr)
	if required && trimmed == "" {
		return ErrInvalidAdminInput
	}
	if utf8.RuneCountInString(trimmed) > maxLen {
		return ErrInvalidAdminInput
	}
	*ptr = &trimmed
	return nil
}

func normalizeRoles(in []string) []string {
	out := make([]string, 0, len(in))
	for _, r := range in {
		norm := strings.ToLower(strings.TrimSpace(r))
		if norm != "" && !slices.Contains(out, norm) {
			out = append(out, norm)
		}
	}
	return out
}

func validateFormsInput(forms []MedicationFormInput) bool {
	for i := range forms {
		f := &forms[i]
		f.FormType = strings.TrimSpace(f.FormType)
		f.DosageUnit = strings.TrimSpace(f.DosageUnit)
		if f.FormType == "" || utf8.RuneCountInString(f.FormType) > 100 ||
			f.DosageValue <= 0 || f.DosageUnit == "" || utf8.RuneCountInString(f.DosageUnit) > 50 ||
			f.PackageQuantity <= 0 {
			return false
		}
		if !validateBrandsInput(f.Brands) {
			return false
		}
	}
	return true
}

func validateUpdateFormsInput(forms []UpdateMedicationFormInput) bool {
	for i := range forms {
		f := &forms[i]
		if f.ID == uuid.Nil {
			return false
		}
		if f.FormType != nil {
			t := strings.TrimSpace(*f.FormType)
			if t == "" || utf8.RuneCountInString(t) > 100 {
				return false
			}
			f.FormType = &t
		}
		if f.DosageValue != nil && *f.DosageValue <= 0 {
			return false
		}
		if f.DosageUnit != nil {
			u := strings.TrimSpace(*f.DosageUnit)
			if u == "" || utf8.RuneCountInString(u) > 50 {
				return false
			}
			f.DosageUnit = &u
		}
		if f.PackageQuantity != nil && *f.PackageQuantity <= 0 {
			return false
		}
		if !validateBrandsInput(f.AddBrands) {
			return false
		}
	}
	return true
}

func validateBrandsInput(brands []MedicationBrandInput) bool {
	for i := range brands {
		b := &brands[i]
		b.TradeName = strings.TrimSpace(b.TradeName)
		b.Manufacturer = strings.TrimSpace(b.Manufacturer)
		b.Country = strings.TrimSpace(b.Country)
		b.RegNumber = strings.TrimSpace(b.RegNumber)
		if b.TradeName == "" || utf8.RuneCountInString(b.TradeName) > 255 ||
			b.Manufacturer == "" || utf8.RuneCountInString(b.Manufacturer) > 255 ||
			b.Country == "" || utf8.RuneCountInString(b.Country) > 100 ||
			b.RegNumber == "" || utf8.RuneCountInString(b.RegNumber) > 100 {
			return false
		}
	}
	return true
}

func validateDoctorProfile(p *DoctorProfileInput) error {
	if p == nil {
		return ErrInvalidAdminInput
	}
	p.LicenseNumber = strings.TrimSpace(p.LicenseNumber)
	p.Specialization = strings.TrimSpace(p.Specialization)
	if p.ClinicID == uuid.Nil || p.LicenseNumber == "" || utf8.RuneCountInString(p.LicenseNumber) > 100 ||
		p.Specialization == "" || utf8.RuneCountInString(p.Specialization) > 150 {
		return ErrInvalidAdminInput
	}
	return nil
}

func validatePharmacistProfile(p *PharmacistProfileInput) error {
	if p == nil {
		return ErrInvalidAdminInput
	}
	p.SpecialistCertNumber = strings.TrimSpace(p.SpecialistCertNumber)
	if p.PharmacyID == uuid.Nil || p.SpecialistCertNumber == "" || utf8.RuneCountInString(p.SpecialistCertNumber) > 100 {
		return ErrInvalidAdminInput
	}
	return nil
}

func validatePatientProfile(p *PatientProfileInput) error {
	if p == nil {
		return ErrInvalidAdminInput
	}
	p.DateOfBirth = strings.TrimSpace(p.DateOfBirth)
	p.Gender = strings.ToLower(strings.TrimSpace(p.Gender))
	dob, err := time.Parse("2006-01-02", p.DateOfBirth)
	if err != nil || dob.After(time.Now().UTC()) || dob.Year() < 1900 {
		return ErrInvalidAdminInput
	}
	if p.Gender != "male" && p.Gender != "female" && p.Gender != "other" {
		return ErrInvalidAdminInput
	}
	if utf8.RuneCountInString(strings.TrimSpace(p.BloodGroup)) > 10 ||
		utf8.RuneCountInString(strings.TrimSpace(p.EmergencyContact)) > 100 {
		return ErrInvalidAdminInput
	}
	return nil
}

func validateOptionalProfiles(req *UpdateUserRolesRequest) error {
	if req.DoctorProfile != nil {
		if err := validateDoctorProfile(req.DoctorProfile); err != nil {
			return err
		}
	}
	if req.PharmacistProfile != nil {
		if err := validatePharmacistProfile(req.PharmacistProfile); err != nil {
			return err
		}
	}
	if req.PatientProfile != nil {
		if err := validatePatientProfile(req.PatientProfile); err != nil {
			return err
		}
	}
	return nil
}

func validateProfiles(req *CreateUserRequest) error {
	if slices.Contains(req.Roles, auth.RoleDoctor) {
		if err := validateDoctorProfile(req.DoctorProfile); err != nil {
			return err
		}
	} else {
		req.DoctorProfile = nil
	}

	if slices.Contains(req.Roles, auth.RolePharmacist) {
		if err := validatePharmacistProfile(req.PharmacistProfile); err != nil {
			return err
		}
	} else {
		req.PharmacistProfile = nil
	}

	if slices.Contains(req.Roles, auth.RolePatient) {
		if err := validatePatientProfile(req.PatientProfile); err != nil {
			return err
		}
	} else {
		req.PatientProfile = nil
	}
	return nil
}
