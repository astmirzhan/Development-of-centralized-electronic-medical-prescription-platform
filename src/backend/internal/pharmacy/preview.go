package pharmacy

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/xjam-byte/erx-platform/backend/internal/auth"
	"github.com/xjam-byte/erx-platform/backend/internal/qr"
)

// ErrInvalidPreviewRequest indicates a missing QR token on preview/verify calls.
var ErrInvalidPreviewRequest = errors.New("qr token is required")

// PreviewRequest represents POST /api/v1/pharmacy/qr/preview input.
type PreviewRequest struct {
	Token string `json:"token"`
}

// PriorDispenseMetadata summarizes an earlier dispensing event when a QR token was already consumed.
type PriorDispenseMetadata struct {
	DispensingEventID uuid.UUID `json:"dispensing_event_id"`
	PharmacyName      string    `json:"pharmacy_name"`
	PharmacistName    string    `json:"pharmacist_name"`
	BrandTradeName    string    `json:"brand_trade_name"`
	QuantityDispensed int       `json:"quantity_dispensed"`
	DispensedAt       time.Time `json:"dispensed_at"`
}

// TokenConsumedError wraps qr.ErrTokenAlreadyConsumed with prior_dispense metadata for 409 responses.
type TokenConsumedError struct {
	PriorDispense *PriorDispenseMetadata `json:"prior_dispense,omitempty"`
}

func (e *TokenConsumedError) Error() string {
	return qr.ErrTokenAlreadyConsumed.Error()
}

func (e *TokenConsumedError) Unwrap() error {
	return qr.ErrTokenAlreadyConsumed
}

// AllowedBrandOption lists a trade brand matching the prescribed INN dosage form.
type AllowedBrandOption struct {
	ID           uuid.UUID `json:"id"`
	TradeName    string    `json:"trade_name"`
	Manufacturer string    `json:"manufacturer"`
	Country      string    `json:"country"`
	RegNumber    string    `json:"reg_number"`
}

// QRPreviewResponse returns pharmacist-facing prescription item details while enforcing
// clinical data minimization (diagnosis, ICD-10 codes, clinical notes, and patient allergies are omitted).
type QRPreviewResponse struct {
	TokenStatus        string               `json:"token_status"`
	TokenExpiresAt     time.Time            `json:"token_expires_at"`
	PrescriptionID     uuid.UUID            `json:"prescription_id"`
	PrescriptionNumber string               `json:"prescription_number"`
	PrescriptionStatus string               `json:"prescription_status"`
	ValidUntil         time.Time            `json:"valid_until"`
	PrescriptionItemID uuid.UUID            `json:"prescription_item_id"`
	PatientName        string               `json:"patient_name"`
	PatientIINMasked   string               `json:"patient_iin_masked"`
	MedicineINNRU      string               `json:"medicine_inn_ru"`
	MedicineINNEN      string               `json:"medicine_inn_en"`
	FormType           string               `json:"form_type"`
	DosageValue        float64              `json:"dosage_value"`
	DosageUnit         string               `json:"dosage_unit"`
	Frequency          string               `json:"frequency"`
	DurationDays       int                  `json:"duration_days"`
	QuantityPrescribed int                  `json:"quantity_prescribed"`
	QuantityDispensed  int                  `json:"quantity_dispensed"`
	QuantityRemaining  int                  `json:"quantity_remaining"`
	InstructionText    string               `json:"instruction_text,omitempty"`
	DoctorName         string               `json:"doctor_name"`
	ClinicName         string               `json:"clinic_name"`
	AllowedBrands      []AllowedBrandOption `json:"allowed_brands"`
}

// PreviewQR validates a single-use QR token for pharmacist preview without consuming it
// and strictly omits diagnosis and patient allergy records.
func (s *Service) PreviewQR(ctx context.Context, actor auth.ActorContext, rawToken string) (*QRPreviewResponse, error) {
	trimmed := strings.TrimSpace(rawToken)
	if trimmed == "" {
		return nil, ErrInvalidPreviewRequest
	}
	if !actor.HasRole(auth.RolePharmacist) {
		return nil, ErrForbiddenPharmacist
	}
	if _, err := s.verifiedPharmacyID(ctx, actor.UserID); err != nil {
		return nil, err
	}

	var (
		itemID     uuid.UUID
		expiresAt  time.Time
		isConsumed bool
	)
	err := s.pool.QueryRow(ctx, `
		SELECT prescription_item_id, expires_at, is_consumed
		FROM qr_tokens
		WHERE token_hash = $1
	`, qr.HashToken(trimmed)).Scan(&itemID, &expiresAt, &isConsumed)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, qr.ErrTokenNotFound
		}
		return nil, fmt.Errorf("lookup qr token for preview: %w", err)
	}

	if isConsumed {
		prior, _ := s.loadPriorDispenseMetadata(ctx, itemID)
		return nil, &TokenConsumedError{PriorDispense: prior}
	}
	now := time.Now().UTC()
	if !expiresAt.After(now) {
		return nil, qr.ErrTokenExpired
	}

	var (
		resp           QRPreviewResponse
		medicineFormID uuid.UUID
		patientIIN     string
		itemStatus     string
	)
	err = s.pool.QueryRow(ctx, `
		SELECT
			p.id,
			p.prescription_number,
			p.status::text,
			p.valid_until,
			pi.id,
			pi.medicine_form_id,
			pi.status::text,
			TRIM(pat.last_name || ' ' || pat.first_name),
			pat.iin,
			m.inn_name_ru,
			m.inn_name_en,
			mf.form_type,
			pi.dosage_value::float8,
			pi.dosage_unit,
			pi.frequency,
			pi.duration_days,
			pi.quantity_prescribed,
			pi.quantity_dispensed,
			COALESCE(pi.instruction_text, ''),
			TRIM(doc.last_name || ' ' || doc.first_name),
			org.name
		FROM prescription_items pi
		JOIN prescriptions p ON p.id = pi.prescription_id
		JOIN users pat ON pat.id = p.patient_id
		JOIN users doc ON doc.id = p.doctor_id
		JOIN organizations org ON org.id = p.clinic_id
		JOIN medicine_forms mf ON mf.id = pi.medicine_form_id
		JOIN medicines m ON m.id = mf.medicine_id
		WHERE pi.id = $1
	`, itemID).Scan(
		&resp.PrescriptionID,
		&resp.PrescriptionNumber,
		&resp.PrescriptionStatus,
		&resp.ValidUntil,
		&resp.PrescriptionItemID,
		&medicineFormID,
		&itemStatus,
		&resp.PatientName,
		&patientIIN,
		&resp.MedicineINNRU,
		&resp.MedicineINNEN,
		&resp.FormType,
		&resp.DosageValue,
		&resp.DosageUnit,
		&resp.Frequency,
		&resp.DurationDays,
		&resp.QuantityPrescribed,
		&resp.QuantityDispensed,
		&resp.InstructionText,
		&resp.DoctorName,
		&resp.ClinicName,
	)
	if err != nil {
		return nil, fmt.Errorf("load qr preview details: %w", err)
	}

	if (resp.PrescriptionStatus != "active" && resp.PrescriptionStatus != "partially_dispensed") || !resp.ValidUntil.After(now) {
		return nil, ErrPrescriptionNotActive
	}
	if itemStatus == "dispensed" || itemStatus == "cancelled" {
		prior, _ := s.loadPriorDispenseMetadata(ctx, itemID)
		if prior != nil {
			return nil, &TokenConsumedError{PriorDispense: prior}
		}
		return nil, ErrItemAlreadyDispensed
	}

	resp.TokenStatus = "active"
	resp.TokenExpiresAt = expiresAt
	resp.PatientIINMasked = maskIIN(patientIIN)
	resp.QuantityRemaining = resp.QuantityPrescribed - resp.QuantityDispensed
	resp.AllowedBrands = []AllowedBrandOption{}

	rows, err := s.pool.Query(ctx, `
		SELECT id, trade_name, manufacturer, country, reg_number
		FROM medicine_brands
		WHERE medicine_form_id = $1
		ORDER BY trade_name ASC
	`, medicineFormID)
	if err != nil {
		return nil, fmt.Errorf("load allowed brands for preview: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var b AllowedBrandOption
		if err := rows.Scan(&b.ID, &b.TradeName, &b.Manufacturer, &b.Country, &b.RegNumber); err != nil {
			return nil, fmt.Errorf("scan allowed brand: %w", err)
		}
		resp.AllowedBrands = append(resp.AllowedBrands, b)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate allowed brands: %w", err)
	}

	return &resp, nil
}

func (s *Service) loadPriorDispenseMetadata(ctx context.Context, itemID uuid.UUID) (*PriorDispenseMetadata, error) {
	var m PriorDispenseMetadata
	err := s.pool.QueryRow(ctx, `
		SELECT de.id, org.name, TRIM(u.last_name || ' ' || u.first_name), mb.trade_name, de.quantity_dispensed, de.dispensed_at
		FROM dispensing_events de
		JOIN organizations org ON org.id = de.pharmacy_id
		JOIN users u ON u.id = de.pharmacist_id
		JOIN medicine_brands mb ON mb.id = de.medicine_brand_id
		WHERE de.prescription_item_id = $1
		ORDER BY de.dispensed_at DESC
		LIMIT 1
	`, itemID).Scan(
		&m.DispensingEventID,
		&m.PharmacyName,
		&m.PharmacistName,
		&m.BrandTradeName,
		&m.QuantityDispensed,
		&m.DispensedAt,
	)
	if err != nil {
		return nil, err
	}
	return &m, nil
}

func maskIIN(iin string) string {
	trimmed := strings.TrimSpace(iin)
	if len(trimmed) <= 4 {
		return "****"
	}
	return strings.Repeat("*", len(trimmed)-4) + trimmed[len(trimmed)-4:]
}
