package admin

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/xjam-byte/erx-platform/backend/internal/audit"
	"github.com/xjam-byte/erx-platform/backend/internal/auth"
	"golang.org/x/crypto/bcrypt"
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
	req.Phone = strings.TrimSpace(req.Phone)
	req.Email = strings.TrimSpace(req.Email)
	req.FirstName = strings.TrimSpace(req.FirstName)
	req.LastName = strings.TrimSpace(req.LastName)
	req.MiddleName = strings.TrimSpace(req.MiddleName)

	if !auth.IsValidIIN(req.IIN) || req.Phone == "" || len(req.Password) < 8 ||
		req.FirstName == "" || req.LastName == "" || len(req.Roles) == 0 {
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
				Payload:    map[string]any{"is_active": u.IsActive},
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
	verified := true
	if req.Verified != nil {
		verified = *req.Verified
	}

	var updated *AdminUserDTO
	err := s.repo.WithTx(ctx, func(tx pgx.Tx) error {
		u, err := s.repo.UpdateUserRolesTx(ctx, tx, targetUserID, actor.UserID, roles, verified)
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
				Payload:    map[string]any{"roles": u.Roles, "verified": verified},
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
	if !validateFormsInput(req.AddForms) {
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
				Payload:    map[string]any{"inn_name_en": m.INNNameEN, "is_antibiotic": m.IsAntibiotic, "is_narcotic": m.IsNarcotic},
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
	for _, f := range forms {
		if strings.TrimSpace(f.FormType) == "" || f.DosageValue <= 0 || strings.TrimSpace(f.DosageUnit) == "" || f.PackageQuantity <= 0 {
			return false
		}
		for _, b := range f.Brands {
			if strings.TrimSpace(b.TradeName) == "" || strings.TrimSpace(b.Manufacturer) == "" || strings.TrimSpace(b.Country) == "" || strings.TrimSpace(b.RegNumber) == "" {
				return false
			}
		}
	}
	return true
}

func validateProfiles(req *CreateUserRequest) error {
	if slices.Contains(req.Roles, auth.RoleDoctor) {
		p := req.DoctorProfile
		if p == nil {
			return ErrInvalidAdminInput
		}
		p.LicenseNumber = strings.TrimSpace(p.LicenseNumber)
		p.Specialization = strings.TrimSpace(p.Specialization)
		if p.LicenseNumber == "" || p.Specialization == "" {
			return ErrInvalidAdminInput
		}
	} else {
		req.DoctorProfile = nil
	}

	if slices.Contains(req.Roles, auth.RolePharmacist) {
		p := req.PharmacistProfile
		if p == nil {
			return ErrInvalidAdminInput
		}
		p.SpecialistCertNumber = strings.TrimSpace(p.SpecialistCertNumber)
		if p.PharmacyID == uuid.Nil || p.SpecialistCertNumber == "" {
			return ErrInvalidAdminInput
		}
	} else {
		req.PharmacistProfile = nil
	}

	if slices.Contains(req.Roles, auth.RolePatient) {
		p := req.PatientProfile
		if p == nil {
			return ErrInvalidAdminInput
		}
		p.Gender = strings.ToLower(strings.TrimSpace(p.Gender))
		if _, err := time.Parse("2006-01-02", strings.TrimSpace(p.DateOfBirth)); err != nil || p.Gender == "" {
			return ErrInvalidAdminInput
		}
		p.DateOfBirth = strings.TrimSpace(p.DateOfBirth)
	} else {
		req.PatientProfile = nil
	}
	return nil
}
