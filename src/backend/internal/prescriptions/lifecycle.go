package prescriptions

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/xjam-byte/erx-platform/backend/internal/audit"
	"github.com/xjam-byte/erx-platform/backend/internal/auth"
	"github.com/xjam-byte/erx-platform/backend/internal/cds"
)

// Domain errors for prescription creation, querying, and cancellation.
var (
	ErrInvalidCreateRequest       = errors.New("invalid prescription create request")
	ErrDoctorNotVerified          = errors.New("verified doctor profile is required")
	ErrClinicMembershipDenied     = errors.New("doctor is not affiliated with the specified clinic")
	ErrPatientNotFound            = errors.New("patient profile not found for provided IIN")
	ErrDiagnosisNotFound          = errors.New("ICD-10 diagnosis code not found")
	ErrMedicineFormNotFound       = errors.New("medicine form not found")
	ErrCannotCancelStatus         = errors.New("prescription cannot be cancelled in its current status")
	ErrCDSBlocked                 = errors.New("clinical decision support blocked prescription")
	ErrCancellationReasonRequired = errors.New("cancellation reason is required")
	ErrPrescriptionExpired        = errors.New("prescription validity period has expired")
)

// CDSBlockedError wraps a non-allowed CDS CheckResult for HTTP 422 responses.
type CDSBlockedError struct {
	Result *cds.CheckResult
}

func (e *CDSBlockedError) Error() string {
	return ErrCDSBlocked.Error()
}

func (e *CDSBlockedError) Unwrap() error {
	return ErrCDSBlocked
}

// CreatePrescriptionItemRequest defines a single line item when creating a draft prescription.
type CreatePrescriptionItemRequest struct {
	MedicineFormID     uuid.UUID `json:"medicine_form_id"`
	DosageValue        float64   `json:"dosage_value"`
	DosageUnit         string    `json:"dosage_unit"`
	Frequency          string    `json:"frequency"`
	DurationDays       int       `json:"duration_days"`
	QuantityPrescribed int       `json:"quantity_prescribed"`
	InstructionText    string    `json:"instruction_text,omitempty"`
}

// CreatePrescriptionRequest defines POST /api/v1/prescriptions input.
type CreatePrescriptionRequest struct {
	PatientIIN    string                          `json:"patient_iin"`
	ClinicID      *uuid.UUID                      `json:"clinic_id,omitempty"`
	DiagnosisCode string                          `json:"diagnosis_code"`
	ValidDays     int                             `json:"valid_days,omitempty"`
	Notes         string                          `json:"notes,omitempty"`
	Justification string                          `json:"justification,omitempty"`
	Items         []CreatePrescriptionItemRequest `json:"items"`
}

// CancelRequest defines optional cancellation reason for PATCH /api/v1/prescriptions/{id}/cancel.
type CancelRequest struct {
	Reason string `json:"reason,omitempty"`
}

// ListFilter carries query parameters and RBAC scope for listing prescriptions.
type ListFilter struct {
	Status     string
	PatientIIN string
	DoctorID   *uuid.UUID
	PatientID  *uuid.UUID
	Limit      int
	Offset     int
}

// PrescriptionItemDTO represents a prescription line item in query and detail responses.
type PrescriptionItemDTO struct {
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

// SignatureSummaryDTO summarizes an EDS signature attached to a prescription.
type SignatureSummaryDTO struct {
	ID                 uuid.UUID `json:"id"`
	EntityType         string    `json:"entity_type"`
	SignerIIN          string    `json:"signer_iin"`
	CertSerialNumber   string    `json:"cert_serial_number"`
	SignedAt           time.Time `json:"signed_at"`
	OCSPStatus         string    `json:"ocsp_status"`
	VerificationStatus string    `json:"verification_status"`
}

// PrescriptionDetailDTO represents a full prescription record with items and signatures.
type PrescriptionDetailDTO struct {
	ID                 uuid.UUID             `json:"id"`
	PrescriptionNumber string                `json:"prescription_number"`
	Status             string                `json:"status"`
	DoctorID           uuid.UUID             `json:"doctor_id"`
	DoctorName         string                `json:"doctor_name"`
	ClinicID           uuid.UUID             `json:"clinic_id"`
	ClinicName         string                `json:"clinic_name"`
	PatientID          uuid.UUID             `json:"patient_id"`
	PatientIIN         string                `json:"patient_iin"`
	PatientName        string                `json:"patient_name"`
	DiagnosisID        int                   `json:"diagnosis_id"`
	ICD10Code          string                `json:"icd10_code"`
	ICD10NameRU        string                `json:"icd10_name_ru"`
	ValidUntil         time.Time             `json:"valid_until"`
	Notes              string                `json:"notes,omitempty"`
	Justification      string                `json:"justification,omitempty"`
	CancellationReason string                `json:"cancellation_reason,omitempty"`
	CancelledAt        *time.Time            `json:"cancelled_at,omitempty"`
	CreatedAt          time.Time             `json:"created_at"`
	UpdatedAt          time.Time             `json:"updated_at"`
	Items              []PrescriptionItemDTO `json:"items"`
	Signatures         []SignatureSummaryDTO `json:"signatures,omitempty"`
}

// PrescriptionListResponse wraps paginated prescription list results.
type PrescriptionListResponse struct {
	Total         int                     `json:"total"`
	Limit         int                     `json:"limit"`
	Offset        int                     `json:"offset"`
	Prescriptions []PrescriptionDetailDTO `json:"prescriptions"`
}

// LifecycleRepository extends prescription storage with create, query, and cancel persistence.
type LifecycleRepository interface {
	TxRunner
	ResolveCreateContext(ctx context.Context, patientIIN, diagnosisCode string) (patientID uuid.UUID, diagnosisID int, err error)
	ExpireOverdue(ctx context.Context) (int64, error)
	CreateDraftTx(ctx context.Context, tx pgx.Tx, doctorID uuid.UUID, req CreatePrescriptionRequest, rxID uuid.UUID, rxNumber string, validUntil time.Time) (*PrescriptionDetailDTO, error)
	ListPrescriptions(ctx context.Context, filter ListFilter) (*PrescriptionListResponse, error)
	GetFullDetail(ctx context.Context, prescriptionID uuid.UUID) (*PrescriptionDetailDTO, error)
	CancelTx(ctx context.Context, tx pgx.Tx, prescriptionID, actorID uuid.UUID, isAdmin bool, reason string) (*PrescriptionDetailDTO, error)
}

// LifecycleService implements prescription CRUD/query/cancellation business rules.
type LifecycleService struct {
	repo        LifecycleRepository
	auditLogger *audit.PGLogger
	cdsEngine   cds.Engine
	logger      *slog.Logger
}

// SetCDSEngine attaches a CDS engine so Create enforces clinical safety checks server-side (B-01).
func (s *LifecycleService) SetCDSEngine(engine cds.Engine) {
	s.cdsEngine = engine
}

// NewLifecycleService constructs a LifecycleService.
func NewLifecycleService(repo LifecycleRepository, auditLogger *audit.PGLogger, logger *slog.Logger) *LifecycleService {
	if logger == nil {
		logger = slog.Default()
	}
	return &LifecycleService{
		repo:        repo,
		auditLogger: auditLogger,
		logger:      logger,
	}
}

// Create creates a draft prescription and logs prescription:created.
func (s *LifecycleService) Create(ctx context.Context, actor auth.ActorContext, req CreatePrescriptionRequest) (*PrescriptionDetailDTO, error) {
	req.PatientIIN = strings.TrimSpace(req.PatientIIN)
	req.DiagnosisCode = strings.TrimSpace(req.DiagnosisCode)
	req.Notes = strings.TrimSpace(req.Notes)
	req.Justification = strings.TrimSpace(req.Justification)

	if !auth.IsValidIIN(req.PatientIIN) || req.DiagnosisCode == "" || len(req.Items) == 0 {
		return nil, ErrInvalidCreateRequest
	}
	if len([]rune(req.Notes)) > 2000 || len([]rune(req.Justification)) > 2000 {
		return nil, ErrInvalidCreateRequest
	}
	formIDs := make([]uuid.UUID, 0, len(req.Items))
	for i := range req.Items {
		it := &req.Items[i]
		it.DosageUnit = strings.TrimSpace(it.DosageUnit)
		it.Frequency = strings.TrimSpace(it.Frequency)
		it.InstructionText = strings.TrimSpace(it.InstructionText)
		if it.MedicineFormID == uuid.Nil || it.DosageValue <= 0 || it.DosageUnit == "" || it.Frequency == "" || it.DurationDays <= 0 || it.QuantityPrescribed <= 0 {
			return nil, ErrInvalidCreateRequest
		}
		if len([]rune(it.DosageUnit)) > 50 || len([]rune(it.Frequency)) > 100 || len([]rune(it.InstructionText)) > 1000 {
			return nil, ErrInvalidCreateRequest
		}
		formIDs = append(formIDs, it.MedicineFormID)
	}

	if s.cdsEngine != nil {
		patientID, diagnosisID, err := s.repo.ResolveCreateContext(ctx, req.PatientIIN, req.DiagnosisCode)
		if err != nil {
			return nil, err
		}
		cdsRes, err := s.cdsEngine.Evaluate(ctx, cds.CheckRequest{
			PatientID:       patientID,
			DiagnosisID:     diagnosisID,
			MedicineFormIDs: formIDs,
			Justification:   req.Justification,
		})
		if err != nil {
			if errors.Is(err, cds.ErrMedicineFormNotFound) {
				return nil, ErrMedicineFormNotFound
			}
			if errors.Is(err, cds.ErrDiagnosisNotFound) {
				return nil, ErrDiagnosisNotFound
			}
			if errors.Is(err, cds.ErrPatientNotFound) {
				return nil, ErrPatientNotFound
			}
			if errors.Is(err, cds.ErrInvalidRequest) {
				return nil, ErrInvalidCreateRequest
			}
			return nil, err
		}
		if !cdsRes.Allowed {
			return nil, &CDSBlockedError{Result: cdsRes}
		}
	}

	validDays := req.ValidDays
	if validDays <= 0 {
		validDays = 30
	}
	if validDays > 365 {
		validDays = 365
	}

	rxID := uuid.New()
	rxNumber := "ERX-" + time.Now().UTC().Format("20060102") + "-" + strings.ToUpper(rxID.String()[:8])
	validUntil := time.Now().UTC().Add(time.Duration(validDays) * 24 * time.Hour)

	var created *PrescriptionDetailDTO
	err := s.repo.WithTx(ctx, func(tx pgx.Tx) error {
		detail, err := s.repo.CreateDraftTx(ctx, tx, actor.UserID, req, rxID, rxNumber, validUntil)
		if err != nil {
			return err
		}
		if s.auditLogger != nil {
			actorID := actor.UserID
			if err := s.auditLogger.AppendTx(ctx, tx, audit.Entry{
				ActorID:    &actorID,
				Action:     "prescription:created",
				EntityType: "prescription",
				EntityID:   &detail.ID,
				Payload: map[string]any{
					"prescription_number": detail.PrescriptionNumber,
					"diagnosis_code":      detail.ICD10Code,
					"item_count":          len(detail.Items),
				},
			}); err != nil {
				return err
			}
		}
		created = detail
		return nil
	})
	if err != nil {
		return nil, err
	}
	return created, nil
}

// List returns role-scoped paginated prescriptions.
func (s *LifecycleService) List(ctx context.Context, actor auth.ActorContext, filter ListFilter) (*PrescriptionListResponse, error) {
	if filter.Limit <= 0 {
		filter.Limit = 20
	}
	if filter.Limit > 100 {
		filter.Limit = 100
	}
	if filter.Offset < 0 {
		filter.Offset = 0
	}
	filter.Status = strings.TrimSpace(strings.ToLower(filter.Status))
	filter.PatientIIN = strings.TrimSpace(filter.PatientIIN)

	switch {
	case actor.HasRole(auth.RoleAdmin):
		// Admin sees all matching filters.
	case actor.HasRole(auth.RoleDoctor):
		docID := actor.UserID
		filter.DoctorID = &docID
	case actor.HasRole(auth.RolePatient):
		patID := actor.UserID
		filter.PatientID = &patID
		filter.PatientIIN = ""
		filter.DoctorID = nil
	default:
		return nil, ErrForbiddenActor
	}

	if _, err := s.repo.ExpireOverdue(ctx); err != nil {
		s.logger.Warn("failed to expire overdue prescriptions before list", "error", err)
	}
	return s.repo.ListPrescriptions(ctx, filter)
}

// GetFullDetail returns prescription details enforcing patient/doctor ownership and auditing 403 attempts.
func (s *LifecycleService) GetFullDetail(ctx context.Context, prescriptionID uuid.UUID, actor auth.ActorContext, ip, ua string) (*PrescriptionDetailDTO, error) {
	detail, err := s.repo.GetFullDetail(ctx, prescriptionID)
	if err != nil {
		return nil, err
	}

	isAuthorized := actor.HasRole(auth.RoleAdmin) ||
		(actor.HasRole(auth.RoleDoctor) && detail.DoctorID == actor.UserID) ||
		(actor.HasRole(auth.RolePatient) && detail.PatientID == actor.UserID)

	if !isAuthorized {
		if s.auditLogger != nil {
			actorID := actor.UserID
			_ = s.auditLogger.Record(ctx, nil, audit.Entry{
				ActorID:    &actorID,
				Action:     "auth:forbidden",
				EntityType: "prescription",
				EntityID:   &prescriptionID,
				Payload: map[string]any{
					"reason":     "cross_actor_prescription_read",
					"actor_role": actor.Role,
				},
				IPAddress: ip,
				UserAgent: ua,
			})
		}
		return nil, ErrForbiddenActor
	}

	return detail, nil
}

// Cancel transitions a draft or active prescription to cancelled and logs prescription:cancelled.
func (s *LifecycleService) Cancel(ctx context.Context, prescriptionID uuid.UUID, actor auth.ActorContext, reason string) (*PrescriptionDetailDTO, error) {
	cleanReason := strings.TrimSpace(reason)
	if cleanReason == "" {
		return nil, ErrCancellationReasonRequired
	}
	isAdmin := actor.HasRole(auth.RoleAdmin)

	var updated *PrescriptionDetailDTO
	err := s.repo.WithTx(ctx, func(tx pgx.Tx) error {
		detail, err := s.repo.CancelTx(ctx, tx, prescriptionID, actor.UserID, isAdmin, cleanReason)
		if err != nil {
			return err
		}
		if s.auditLogger != nil {
			actorID := actor.UserID
			if err := s.auditLogger.AppendTx(ctx, tx, audit.Entry{
				ActorID:    &actorID,
				Action:     "prescription:cancelled",
				EntityType: "prescription",
				EntityID:   &detail.ID,
				Payload: map[string]any{
					"prescription_number": detail.PrescriptionNumber,
					"reason":              cleanReason,
				},
			}); err != nil {
				return err
			}
		}
		updated = detail
		return nil
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}
