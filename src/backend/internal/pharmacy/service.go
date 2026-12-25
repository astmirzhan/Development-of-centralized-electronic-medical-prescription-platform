package pharmacy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/xjam-byte/erx-platform/backend/internal/audit"
	"github.com/xjam-byte/erx-platform/backend/internal/auth"
	"github.com/xjam-byte/erx-platform/backend/internal/database"
	"github.com/xjam-byte/erx-platform/backend/internal/pki"
	"github.com/xjam-byte/erx-platform/backend/internal/qr"
)

// Domain errors for atomic dispensing.
var (
	ErrInvalidDispenseRequest = errors.New("invalid dispensing request")
	ErrForbiddenPharmacist    = errors.New("actor is not a verified pharmacist")
	ErrPrescriptionNotActive  = errors.New("prescription is not active or has expired")
	ErrItemAlreadyDispensed   = errors.New("prescription item is already fully dispensed or cancelled")
	ErrInsufficientQuantity   = errors.New("requested quantity exceeds remaining prescribed quantity")
	ErrBrandMismatch          = errors.New("medicine brand does not match prescribed medicine form")
	ErrPrescriptionIDMismatch = errors.New("QR token does not belong to the requested prescription")
)

// DispenseRequest represents a pharmacist's request to fulfill an item using a single-use QR token.
type DispenseRequest struct {
	QRToken                string     `json:"qr_token"`
	MedicineBrandID        uuid.UUID  `json:"medicine_brand_id"`
	Quantity               int        `json:"quantity"`
	Notes                  string     `json:"notes,omitempty"`
	CMSSignature           string     `json:"cms_signature"`
	ExpectedPrescriptionID *uuid.UUID `json:"-"`
	ClientIP               string     `json:"-"`
	UserAgent              string     `json:"-"`
}

// DispenseResult summarizes the committed atomic dispensing transaction.
type DispenseResult struct {
	DispensingEventID  uuid.UUID `json:"dispensing_event_id"`
	PrescriptionID     uuid.UUID `json:"prescription_id"`
	PrescriptionItemID uuid.UUID `json:"prescription_item_id"`
	QuantityDispensed  int       `json:"quantity_dispensed"`
	TotalDispensed     int       `json:"total_dispensed"`
	RemainingQuantity  int       `json:"remaining_quantity"`
	ItemStatus         string    `json:"item_status"`
	PrescriptionStatus string    `json:"prescription_status"`
	SignatureID        uuid.UUID `json:"signature_id"`
	DispensedAt        time.Time `json:"dispensed_at"`
}

// DispensingCanonicalRequest represents POST /api/v1/pharmacy/dispensing/canonical input.
type DispensingCanonicalRequest struct {
	QRToken         string    `json:"qr_token"`
	MedicineBrandID uuid.UUID `json:"medicine_brand_id"`
	Quantity        int       `json:"quantity"`
}

// DispensingCanonicalPayload returns the deterministic JSON payload and SHA-256 hex hash
// for pharmacist NCALayer EDS signing.
type DispensingCanonicalPayload struct {
	CanonicalJSON json.RawMessage `json:"canonical_json"`
	PayloadHash   string          `json:"payload_hash"`
}

// BuildDispensingCanonical produces the deterministic JSON payload signed by the pharmacist's EDS.
func BuildDispensingCanonical(qrToken, pharmacistIIN string, medicineBrandID uuid.UUID, quantity int) ([]byte, error) {
	payload := struct {
		QRTokenHash     string `json:"qr_token_hash"`
		PharmacistIIN   string `json:"pharmacist_iin"`
		MedicineBrandID string `json:"medicine_brand_id"`
		Quantity        int    `json:"quantity"`
	}{
		QRTokenHash:     qr.HashToken(strings.TrimSpace(qrToken)),
		PharmacistIIN:   strings.TrimSpace(pharmacistIIN),
		MedicineBrandID: medicineBrandID.String(),
		Quantity:        quantity,
	}
	return json.Marshal(payload)
}

// GetDispensingCanonical builds the deterministic dispensing payload and SHA-256 digest
// signed by the authenticated verified pharmacist before calling Dispense.
func (s *Service) GetDispensingCanonical(ctx context.Context, actor auth.ActorContext, req DispensingCanonicalRequest) (*DispensingCanonicalPayload, error) {
	if !actor.HasRole(auth.RolePharmacist) || strings.TrimSpace(actor.IIN) == "" {
		return nil, ErrForbiddenPharmacist
	}
	if _, err := s.verifiedPharmacyID(ctx, actor.UserID); err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.QRToken) == "" || req.MedicineBrandID == uuid.Nil || req.Quantity <= 0 {
		return nil, ErrInvalidDispenseRequest
	}

	raw, err := BuildDispensingCanonical(req.QRToken, actor.IIN, req.MedicineBrandID, req.Quantity)
	if err != nil {
		return nil, fmt.Errorf("build dispensing canonical payload: %w", err)
	}
	return &DispensingCanonicalPayload{
		CanonicalJSON: json.RawMessage(raw),
		PayloadHash:   pki.SHA256Hex(raw),
	}, nil
}

// Service coordinates atomic QR token consumption, EDS verification, and quantity updates.
type Service struct {
	pool        *pgxpool.Pool
	qrRepo      qr.Repository
	sigRepo     pki.SignatureRepository
	verifier    pki.Verifier
	auditLogger audit.Logger
	logger      *slog.Logger
}

// NewService constructs an atomic pharmacy dispensing service.
func NewService(
	pool *pgxpool.Pool,
	qrRepo qr.Repository,
	sigRepo pki.SignatureRepository,
	verifier pki.Verifier,
	auditLogger audit.Logger,
	logger *slog.Logger,
) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{
		pool:        pool,
		qrRepo:      qrRepo,
		sigRepo:     sigRepo,
		verifier:    verifier,
		auditLogger: auditLogger,
		logger:      logger,
	}
}

// Dispense atomically validates the single-use QR token, locks the prescription item,
// verifies the pharmacist's EDS signature (before taking row locks), records dispensing_events,
// and updates statuses.
func (s *Service) Dispense(ctx context.Context, actor auth.ActorContext, req DispenseRequest) (*DispenseResult, error) {
	if strings.TrimSpace(req.QRToken) == "" || req.MedicineBrandID == uuid.Nil || req.Quantity <= 0 {
		return nil, ErrInvalidDispenseRequest
	}
	if s.verifier != nil && strings.TrimSpace(req.CMSSignature) == "" {
		return nil, ErrInvalidDispenseRequest
	}
	if !actor.HasRole(auth.RolePharmacist) || strings.TrimSpace(actor.IIN) == "" {
		s.recordDispenseRejected(ctx, nil, req, actor, ErrForbiddenPharmacist)
		return nil, ErrForbiddenPharmacist
	}

	// Pre-lock verification: check pharmacist profile and execute external NCANode HTTP
	// signature check BEFORE opening the transaction or acquiring FOR UPDATE row locks.
	actorID := actor.UserID
	pharmacyID, err := s.verifiedPharmacyID(ctx, actor.UserID)
	if err != nil {
		if errors.Is(err, ErrForbiddenPharmacist) {
			s.recordDispenseRejected(ctx, &actorID, req, actor, err)
		}
		return nil, err
	}

	var verifiedSig *pki.VerificationResult
	if s.verifier != nil {
		canonicalBytes, err := BuildDispensingCanonical(req.QRToken, actor.IIN, req.MedicineBrandID, req.Quantity)
		if err != nil {
			return nil, err
		}
		verifiedSig, err = s.verifier.VerifyCMS(ctx, req.CMSSignature, canonicalBytes, actor.IIN)
		if err != nil {
			s.recordDispenseRejected(ctx, &actorID, req, actor, err)
			return nil, err
		}
	}

	var result *DispenseResult
	err = database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		// Layer 1: Single-use QR token row lock (FOR UPDATE).
		tok, err := s.qrRepo.FindAndLockForRedemption(ctx, tx, req.QRToken)
		if err != nil {
			return err
		}

		// Layer 2: Lock prescription_item and parent prescription (FOR UPDATE).
		var (
			prescriptionID     uuid.UUID
			medicineFormID     uuid.UUID
			qtyPrescribed      int
			qtyDispensed       int
			itemStatus         string
			prescriptionStatus string
			validUntil         time.Time
		)
		err = tx.QueryRow(ctx, `
			SELECT
				pi.prescription_id,
				pi.medicine_form_id,
				pi.quantity_prescribed,
				pi.quantity_dispensed,
				pi.status::text,
				p.status::text,
				p.valid_until
			FROM prescription_items pi
			JOIN prescriptions p ON p.id = pi.prescription_id
			WHERE pi.id = $1
			FOR UPDATE OF pi, p
		`, tok.PrescriptionItemID).Scan(
			&prescriptionID,
			&medicineFormID,
			&qtyPrescribed,
			&qtyDispensed,
			&itemStatus,
			&prescriptionStatus,
			&validUntil,
		)
		if err != nil {
			return fmt.Errorf("lock prescription item: %w", err)
		}

		now := time.Now().UTC()
		if req.ExpectedPrescriptionID != nil && *req.ExpectedPrescriptionID != prescriptionID {
			return ErrPrescriptionIDMismatch
		}
		if (prescriptionStatus != "active" && prescriptionStatus != "partially_dispensed") || !validUntil.After(now) {
			return ErrPrescriptionNotActive
		}
		if itemStatus == "dispensed" || itemStatus == "cancelled" {
			return ErrItemAlreadyDispensed
		}
		remaining := qtyPrescribed - qtyDispensed
		if req.Quantity > remaining {
			return ErrInsufficientQuantity
		}

		// Verify chosen trade brand matches the prescribed medicine form.
		var brandFormID uuid.UUID
		err = tx.QueryRow(ctx, `
			SELECT medicine_form_id FROM medicine_brands WHERE id = $1
		`, req.MedicineBrandID).Scan(&brandFormID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrBrandMismatch
			}
			return fmt.Errorf("lookup medicine brand: %w", err)
		}
		if brandFormID != medicineFormID {
			return ErrBrandMismatch
		}

		// Generate dispensing event ID once so signatures.entity_id, dispensing_events.id,
		// and audit_logs.entity_id always reference the exact same record.
		eventID := uuid.New()

		var sigID uuid.UUID
		if verifiedSig != nil {
			sigID, err = s.sigRepo.SaveTx(ctx, tx, pki.SignatureRecord{
				EntityType:         pki.EntityDispensing,
				EntityID:           eventID,
				SignerUserID:       actor.UserID,
				SignerIIN:          verifiedSig.SignerIIN,
				CertSerialNumber:   verifiedSig.CertSerialNumber,
				RawSignature:       verifiedSig.RawSignature,
				SignatureHash:      verifiedSig.SignedDataHash,
				SignedAt:           now,
				OCSPStatus:         verifiedSig.OCSPStatus,
				VerificationStatus: "verified",
			})
			if err != nil {
				return err
			}
		}

		// Consume the single-use QR token.
		if err := s.qrRepo.MarkConsumedTx(ctx, tx, tok.ID, actor.UserID); err != nil {
			return err
		}

		// Layer 3: Update item quantity (protected by PostgreSQL CHECK constraint as well).
		newTotal := qtyDispensed + req.Quantity
		newItemStatus := "partially_dispensed"
		if newTotal == qtyPrescribed {
			newItemStatus = "dispensed"
		}
		if _, err := tx.Exec(ctx, `
			UPDATE prescription_items
			SET quantity_dispensed = $2,
				status = $3::prescription_item_status_enum
			WHERE id = $1
		`, tok.PrescriptionItemID, newTotal, newItemStatus); err != nil {
			return fmt.Errorf("update prescription item quantity: %w", err)
		}

		var sigPtr *uuid.UUID
		if sigID != uuid.Nil {
			sigPtr = &sigID
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO dispensing_events (
				id, prescription_item_id, pharmacist_id, pharmacy_id, medicine_brand_id,
				quantity_dispensed, dispensed_at, notes, signature_id
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		`,
			eventID,
			tok.PrescriptionItemID,
			actor.UserID,
			pharmacyID,
			req.MedicineBrandID,
			req.Quantity,
			now,
			nullIfEmpty(req.Notes),
			sigPtr,
		); err != nil {
			return fmt.Errorf("insert dispensing event: %w", err)
		}

		// Update parent prescription status based on remaining open items.
		var openItems int
		if err := tx.QueryRow(ctx, `
			SELECT count(*)
			FROM prescription_items
			WHERE prescription_id = $1
			  AND status NOT IN ('dispensed', 'cancelled')
		`, prescriptionID).Scan(&openItems); err != nil {
			return fmt.Errorf("check remaining prescription items: %w", err)
		}

		newRxStatus := "partially_dispensed"
		if openItems == 0 {
			newRxStatus = "fully_dispensed"
		}
		if _, err := tx.Exec(ctx, `
			UPDATE prescriptions
			SET status = $2::prescription_status_enum, updated_at = NOW()
			WHERE id = $1
		`, prescriptionID, newRxStatus); err != nil {
			return fmt.Errorf("update prescription status: %w", err)
		}

		if s.auditLogger != nil {
			actorID := actor.UserID
			entityID := eventID
			if err := s.auditLogger.AppendTx(ctx, tx, audit.Entry{
				ActorID:    &actorID,
				Action:     "prescription:dispense",
				EntityType: "dispensing_event",
				EntityID:   &entityID,
				Payload: map[string]any{
					"prescription_id":      prescriptionID,
					"prescription_item_id": tok.PrescriptionItemID,
					"quantity_dispensed":   req.Quantity,
					"total_dispensed":      newTotal,
					"prescription_status":  newRxStatus,
				},
				IPAddress: req.ClientIP,
				UserAgent: req.UserAgent,
			}); err != nil {
				return err
			}
		}

		result = &DispenseResult{
			DispensingEventID:  eventID,
			PrescriptionID:     prescriptionID,
			PrescriptionItemID: tok.PrescriptionItemID,
			QuantityDispensed:  req.Quantity,
			TotalDispensed:     newTotal,
			RemainingQuantity:  qtyPrescribed - newTotal,
			ItemStatus:         newItemStatus,
			PrescriptionStatus: newRxStatus,
			SignatureID:        sigID,
			DispensedAt:        now,
		}
		return nil
	})
	if err != nil {
		if isBusinessOrSecurityRejection(err) {
			s.recordDispenseRejected(ctx, &actorID, req, actor, err)
		}
		return nil, err
	}

	s.logger.Info("medication_dispensed",
		"event_id", result.DispensingEventID,
		"item_id", result.PrescriptionItemID,
		"qty", result.QuantityDispensed,
		"rx_status", result.PrescriptionStatus,
	)
	return result, nil
}

type standaloneAuditRecorder interface {
	Record(ctx context.Context, db any, entry audit.Entry) error
}

func (s *Service) recordDispenseRejected(ctx context.Context, actorID *uuid.UUID, req DispenseRequest, actor auth.ActorContext, reasonErr error) {
	rec, ok := s.auditLogger.(standaloneAuditRecorder)
	if !ok || s.pool == nil {
		return
	}
	payload := map[string]any{
		"reason":            reasonErr.Error(),
		"medicine_brand_id": req.MedicineBrandID,
		"quantity":          req.Quantity,
		"qr_token_hash":     qr.HashToken(strings.TrimSpace(req.QRToken)),
		"pharmacist_iin":    actor.IIN,
	}
	if req.ExpectedPrescriptionID != nil {
		payload["expected_prescription_id"] = *req.ExpectedPrescriptionID
	}
	if err := rec.Record(ctx, s.pool, audit.Entry{
		ActorID:    actorID,
		Action:     "prescription:dispense_rejected",
		EntityType: "dispensing_event",
		EntityID:   req.ExpectedPrescriptionID,
		Payload:    payload,
		IPAddress:  req.ClientIP,
		UserAgent:  req.UserAgent,
	}); err != nil {
		s.logger.Warn("failed to record dispense rejection audit", "error", err)
	}
}

func isBusinessOrSecurityRejection(err error) bool {
	return errors.Is(err, ErrForbiddenPharmacist) ||
		errors.Is(err, ErrPrescriptionNotActive) ||
		errors.Is(err, ErrItemAlreadyDispensed) ||
		errors.Is(err, ErrInsufficientQuantity) ||
		errors.Is(err, ErrBrandMismatch) ||
		errors.Is(err, ErrPrescriptionIDMismatch) ||
		errors.Is(err, qr.ErrTokenNotFound) ||
		errors.Is(err, qr.ErrTokenExpired) ||
		errors.Is(err, qr.ErrTokenAlreadyConsumed) ||
		errors.Is(err, pki.ErrInvalidSignature) ||
		errors.Is(err, pki.ErrCertificateRevoked) ||
		errors.Is(err, pki.ErrSignerIINMismatch) ||
		errors.Is(err, pki.ErrPayloadMismatch)
}

func nullIfEmpty(s string) *string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return &s
}

func (s *Service) verifiedPharmacyID(ctx context.Context, userID uuid.UUID) (uuid.UUID, error) {
	var (
		pharmacyID uuid.UUID
		verified   bool
	)
	err := s.pool.QueryRow(ctx, `
		SELECT pharmacy_id, is_verified
		FROM pharmacist_profiles
		WHERE user_id = $1
	`, userID).Scan(&pharmacyID, &verified)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, ErrForbiddenPharmacist
		}
		return uuid.Nil, fmt.Errorf("lookup pharmacist profile: %w", err)
	}
	if !verified {
		return uuid.Nil, ErrForbiddenPharmacist
	}
	return pharmacyID, nil
}
