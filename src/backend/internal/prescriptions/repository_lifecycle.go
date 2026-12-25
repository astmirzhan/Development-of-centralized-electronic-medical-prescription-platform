package prescriptions

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// ResolveCreateContext resolves patient UUID and ICD-10 diagnosis ID for CDS pre-checks.
func (r *PGRepository) ResolveCreateContext(ctx context.Context, patientIIN, diagnosisCode string) (uuid.UUID, int, error) {
	var patientID uuid.UUID
	if err := r.pool.QueryRow(ctx, `
		SELECT u.id
		FROM users u
		JOIN patient_profiles pp ON pp.user_id = u.id
		WHERE u.iin = $1 AND u.is_active = true
	`, patientIIN).Scan(&patientID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, 0, ErrPatientNotFound
		}
		return uuid.Nil, 0, fmt.Errorf("resolve patient by iin: %w", err)
	}

	var diagnosisID int
	if err := r.pool.QueryRow(ctx, `SELECT id FROM icd10_codes WHERE code = $1`, diagnosisCode).Scan(&diagnosisID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, 0, ErrDiagnosisNotFound
		}
		return uuid.Nil, 0, fmt.Errorf("resolve icd10 diagnosis: %w", err)
	}
	return patientID, diagnosisID, nil
}

// ExpireOverdue transitions active or partially dispensed prescriptions past valid_until to expired.
func (r *PGRepository) ExpireOverdue(ctx context.Context) (int64, error) {
	tag, err := r.pool.Exec(ctx, `
		UPDATE prescriptions
		SET status = 'expired', updated_at = NOW()
		WHERE status IN ('active', 'partially_dispensed')
		  AND valid_until <= NOW()
	`)
	if err != nil {
		return 0, fmt.Errorf("expire overdue prescriptions: %w", err)
	}
	return tag.RowsAffected(), nil
}

// CreateDraftTx validates doctor, clinic, patient, diagnosis, and forms, then inserts a draft prescription.
func (r *PGRepository) CreateDraftTx(
	ctx context.Context,
	tx pgx.Tx,
	doctorID uuid.UUID,
	req CreatePrescriptionRequest,
	rxID uuid.UUID,
	rxNumber string,
	validUntil time.Time,
) (*PrescriptionDetailDTO, error) {
	var isVerified bool
	if err := tx.QueryRow(ctx, `SELECT is_verified FROM doctor_profiles WHERE user_id = $1`, doctorID).Scan(&isVerified); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrDoctorNotVerified
		}
		return nil, fmt.Errorf("check doctor profile: %w", err)
	}
	if !isVerified {
		return nil, ErrDoctorNotVerified
	}

	var clinicID uuid.UUID
	if req.ClinicID != nil && *req.ClinicID != uuid.Nil {
		var ok int
		err := tx.QueryRow(ctx, `
			SELECT 1 FROM doctor_clinics WHERE doctor_id = $1 AND clinic_id = $2
		`, doctorID, *req.ClinicID).Scan(&ok)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, ErrClinicMembershipDenied
			}
			return nil, fmt.Errorf("verify doctor clinic: %w", err)
		}
		clinicID = *req.ClinicID
	} else {
		err := tx.QueryRow(ctx, `
			SELECT clinic_id FROM doctor_clinics
			WHERE doctor_id = $1
			ORDER BY is_primary DESC, created_at ASC
			LIMIT 1
		`, doctorID).Scan(&clinicID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, ErrClinicMembershipDenied
			}
			return nil, fmt.Errorf("resolve primary doctor clinic: %w", err)
		}
	}

	var patientID uuid.UUID
	err := tx.QueryRow(ctx, `
		SELECT u.id
		FROM users u
		JOIN patient_profiles pp ON pp.user_id = u.id
		WHERE u.iin = $1 AND u.is_active = true
	`, req.PatientIIN).Scan(&patientID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrPatientNotFound
		}
		return nil, fmt.Errorf("resolve patient by iin: %w", err)
	}

	var diagnosisID int
	err = tx.QueryRow(ctx, `SELECT id FROM icd10_codes WHERE code = $1`, req.DiagnosisCode).Scan(&diagnosisID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrDiagnosisNotFound
		}
		return nil, fmt.Errorf("resolve icd10 diagnosis: %w", err)
	}

	var notesPtr *string
	if req.Notes != "" {
		notesPtr = &req.Notes
	}
	var justPtr *string
	if req.Justification != "" {
		justPtr = &req.Justification
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO prescriptions (id, prescription_number, doctor_id, clinic_id, patient_id, diagnosis_id, status, valid_until, notes, justification)
		VALUES ($1, $2, $3, $4, $5, $6, 'draft', $7, $8, $9)
	`, rxID, rxNumber, doctorID, clinicID, patientID, diagnosisID, validUntil.UTC(), notesPtr, justPtr); err != nil {
		return nil, fmt.Errorf("insert draft prescription: %w", err)
	}

	for _, it := range req.Items {
		var formCheck uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT id FROM medicine_forms WHERE id = $1`, it.MedicineFormID).Scan(&formCheck); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, ErrMedicineFormNotFound
			}
			return nil, fmt.Errorf("verify medicine_form: %w", err)
		}
		var instrPtr *string
		if it.InstructionText != "" {
			instrPtr = &it.InstructionText
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO prescription_items (
				prescription_id, medicine_form_id, dosage_value, dosage_unit,
				frequency, duration_days, quantity_prescribed, instruction_text
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		`, rxID, it.MedicineFormID, it.DosageValue, it.DosageUnit, it.Frequency, it.DurationDays, it.QuantityPrescribed, instrPtr); err != nil {
			return nil, fmt.Errorf("insert prescription item: %w", err)
		}
	}

	return loadFullDetail(ctx, tx, rxID)
}

// ListPrescriptions returns role-scoped prescriptions with batch-loaded items.
func (r *PGRepository) ListPrescriptions(ctx context.Context, filter ListFilter) (*PrescriptionListResponse, error) {
	where := make([]string, 0, 4)
	args := make([]any, 0, 6)
	nextArg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}

	if filter.DoctorID != nil {
		where = append(where, "p.doctor_id = "+nextArg(*filter.DoctorID))
	}
	if filter.PatientID != nil {
		where = append(where, "p.patient_id = "+nextArg(*filter.PatientID))
	}
	if filter.Status != "" {
		where = append(where, "p.status::text = "+nextArg(filter.Status))
	}
	if filter.PatientIIN != "" {
		where = append(where, "pat.iin = "+nextArg(filter.PatientIIN))
	}

	whereClause := ""
	if len(where) > 0 {
		whereClause = "WHERE " + strings.Join(where, " AND ")
	}

	var total int
	countSQL := `
		SELECT COUNT(*)
		FROM prescriptions p
		JOIN users pat ON pat.id = p.patient_id
		` + whereClause
	if err := r.pool.QueryRow(ctx, countSQL, args...).Scan(&total); err != nil {
		return nil, fmt.Errorf("count prescriptions: %w", err)
	}

	limitPH := nextArg(filter.Limit)
	offsetPH := nextArg(filter.Offset)

	querySQL := `
		SELECT p.id, p.prescription_number, p.status::text,
		       p.doctor_id, TRIM(doc.last_name || ' ' || doc.first_name),
		       p.clinic_id, org.name,
		       p.patient_id, pat.iin, TRIM(pat.last_name || ' ' || pat.first_name),
		       p.diagnosis_id, ic.code, ic.name_ru,
		       p.valid_until, COALESCE(p.notes, ''), COALESCE(p.justification, ''), COALESCE(p.cancellation_reason, ''), p.cancelled_at,
		       p.created_at, p.updated_at
		FROM prescriptions p
		JOIN users doc ON doc.id = p.doctor_id
		JOIN organizations org ON org.id = p.clinic_id
		JOIN users pat ON pat.id = p.patient_id
		JOIN icd10_codes ic ON ic.id = p.diagnosis_id
		` + whereClause + `
		ORDER BY p.created_at DESC
		LIMIT ` + limitPH + ` OFFSET ` + offsetPH

	rows, err := r.pool.Query(ctx, querySQL, args...)
	if err != nil {
		return nil, fmt.Errorf("list prescriptions: %w", err)
	}
	defer rows.Close()

	list := make([]PrescriptionDetailDTO, 0)
	rxIDs := make([]uuid.UUID, 0)
	rxIdx := make(map[uuid.UUID]int)
	for rows.Next() {
		var d PrescriptionDetailDTO
		if err := rows.Scan(
			&d.ID, &d.PrescriptionNumber, &d.Status,
			&d.DoctorID, &d.DoctorName,
			&d.ClinicID, &d.ClinicName,
			&d.PatientID, &d.PatientIIN, &d.PatientName,
			&d.DiagnosisID, &d.ICD10Code, &d.ICD10NameRU,
			&d.ValidUntil, &d.Notes, &d.Justification, &d.CancellationReason, &d.CancelledAt,
			&d.CreatedAt, &d.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan prescription: %w", err)
		}
		d.Items = []PrescriptionItemDTO{}
		rxIdx[d.ID] = len(list)
		rxIDs = append(rxIDs, d.ID)
		list = append(list, d)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate prescriptions: %w", err)
	}

	if len(rxIDs) > 0 {
		itemRows, err := r.pool.Query(ctx, `
			SELECT pi.id, pi.prescription_id, pi.medicine_form_id,
			       m.inn_name_ru, m.inn_name_en,
			       mf.form_type, pi.dosage_value::float8, pi.dosage_unit,
			       pi.frequency, pi.duration_days, pi.quantity_prescribed, pi.quantity_dispensed,
			       pi.status::text, COALESCE(pi.instruction_text, '')
			FROM prescription_items pi
			JOIN medicine_forms mf ON mf.id = pi.medicine_form_id
			JOIN medicines m ON m.id = mf.medicine_id
			WHERE pi.prescription_id = ANY($1)
			ORDER BY pi.id ASC
		`, rxIDs)
		if err != nil {
			return nil, fmt.Errorf("batch load items: %w", err)
		}
		defer itemRows.Close()

		for itemRows.Next() {
			var (
				it   PrescriptionItemDTO
				rxID uuid.UUID
			)
			if err := itemRows.Scan(
				&it.ID, &rxID, &it.MedicineFormID,
				&it.INNNameRU, &it.INNNameEN,
				&it.FormType, &it.DosageValue, &it.DosageUnit,
				&it.Frequency, &it.DurationDays, &it.QuantityPrescribed, &it.QuantityDispensed,
				&it.Status, &it.InstructionText,
			); err != nil {
				return nil, fmt.Errorf("scan item: %w", err)
			}
			if idx, ok := rxIdx[rxID]; ok {
				list[idx].Items = append(list[idx].Items, it)
			}
		}
		if err := itemRows.Err(); err != nil {
			return nil, fmt.Errorf("iterate items: %w", err)
		}
	}

	return &PrescriptionListResponse{
		Total:         total,
		Limit:         filter.Limit,
		Offset:        filter.Offset,
		Prescriptions: list,
	}, nil
}

// GetFullDetail loads a complete prescription DTO including items and signatures.
func (r *PGRepository) GetFullDetail(ctx context.Context, prescriptionID uuid.UUID) (*PrescriptionDetailDTO, error) {
	return loadFullDetail(ctx, r.pool, prescriptionID)
}

// CancelTx locks a prescription row and cancels it if in draft or active status.
func (r *PGRepository) CancelTx(ctx context.Context, tx pgx.Tx, prescriptionID, actorID uuid.UUID, isAdmin bool, reason string) (*PrescriptionDetailDTO, error) {
	var (
		doctorID uuid.UUID
		status   string
	)
	err := tx.QueryRow(ctx, `
		SELECT doctor_id, status::text
		FROM prescriptions
		WHERE id = $1
		FOR UPDATE
	`, prescriptionID).Scan(&doctorID, &status)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrPrescriptionNotFound
		}
		return nil, fmt.Errorf("lock prescription for cancel: %w", err)
	}

	if !isAdmin && doctorID != actorID {
		return nil, ErrForbiddenActor
	}
	if status != "draft" && status != "active" {
		return nil, ErrCannotCancelStatus
	}

	var reasonPtr *string
	if reason != "" {
		reasonPtr = &reason
	}
	if _, err := tx.Exec(ctx, `
		UPDATE prescriptions
		SET status = 'cancelled',
		    cancellation_reason = $2,
		    cancelled_by = $3,
		    cancelled_at = NOW(),
		    updated_at = NOW()
		WHERE id = $1
	`, prescriptionID, reasonPtr, actorID); err != nil {
		return nil, fmt.Errorf("cancel prescription: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE qr_tokens
		SET expires_at = NOW()
		WHERE is_consumed = false
		  AND expires_at > NOW()
		  AND prescription_item_id IN (SELECT id FROM prescription_items WHERE prescription_id = $1)
	`, prescriptionID); err != nil {
		return nil, fmt.Errorf("expire qr tokens on cancel: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		UPDATE prescription_items
		SET status = 'cancelled'
		WHERE prescription_id = $1 AND status = 'pending'
	`, prescriptionID); err != nil {
		return nil, fmt.Errorf("cancel prescription items: %w", err)
	}

	return loadFullDetail(ctx, tx, prescriptionID)
}

func loadFullDetail(ctx context.Context, q rowQuerier, prescriptionID uuid.UUID) (*PrescriptionDetailDTO, error) {
	var d PrescriptionDetailDTO
	err := q.QueryRow(ctx, `
		SELECT p.id, p.prescription_number, p.status::text,
		       p.doctor_id, TRIM(doc.last_name || ' ' || doc.first_name),
		       p.clinic_id, org.name,
		       p.patient_id, pat.iin, TRIM(pat.last_name || ' ' || pat.first_name),
		       p.diagnosis_id, ic.code, ic.name_ru,
		       p.valid_until, COALESCE(p.notes, ''), COALESCE(p.justification, ''), COALESCE(p.cancellation_reason, ''), p.cancelled_at,
		       p.created_at, p.updated_at
		FROM prescriptions p
		JOIN users doc ON doc.id = p.doctor_id
		JOIN organizations org ON org.id = p.clinic_id
		JOIN users pat ON pat.id = p.patient_id
		JOIN icd10_codes ic ON ic.id = p.diagnosis_id
		WHERE p.id = $1
	`, prescriptionID).Scan(
		&d.ID, &d.PrescriptionNumber, &d.Status,
		&d.DoctorID, &d.DoctorName,
		&d.ClinicID, &d.ClinicName,
		&d.PatientID, &d.PatientIIN, &d.PatientName,
		&d.DiagnosisID, &d.ICD10Code, &d.ICD10NameRU,
		&d.ValidUntil, &d.Notes, &d.Justification, &d.CancellationReason, &d.CancelledAt,
		&d.CreatedAt, &d.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrPrescriptionNotFound
		}
		return nil, fmt.Errorf("load prescription detail: %w", err)
	}

	itemRows, err := q.Query(ctx, `
		SELECT pi.id, pi.medicine_form_id, m.inn_name_ru, m.inn_name_en,
		       mf.form_type, pi.dosage_value::float8, pi.dosage_unit,
		       pi.frequency, pi.duration_days, pi.quantity_prescribed, pi.quantity_dispensed,
		       pi.status::text, COALESCE(pi.instruction_text, '')
		FROM prescription_items pi
		JOIN medicine_forms mf ON mf.id = pi.medicine_form_id
		JOIN medicines m ON m.id = mf.medicine_id
		WHERE pi.prescription_id = $1
		ORDER BY pi.id ASC
	`, prescriptionID)
	if err != nil {
		return nil, fmt.Errorf("load detail items: %w", err)
	}
	defer itemRows.Close()

	d.Items = []PrescriptionItemDTO{}
	for itemRows.Next() {
		var it PrescriptionItemDTO
		if err := itemRows.Scan(
			&it.ID, &it.MedicineFormID, &it.INNNameRU, &it.INNNameEN,
			&it.FormType, &it.DosageValue, &it.DosageUnit,
			&it.Frequency, &it.DurationDays, &it.QuantityPrescribed, &it.QuantityDispensed,
			&it.Status, &it.InstructionText,
		); err != nil {
			return nil, fmt.Errorf("scan detail item: %w", err)
		}
		d.Items = append(d.Items, it)
	}
	if err := itemRows.Err(); err != nil {
		return nil, fmt.Errorf("iterate detail items: %w", err)
	}

	sigRows, err := q.Query(ctx, `
		SELECT id, entity_type::text, signer_iin, cert_serial_number, signed_at, ocsp_status, verification_status
		FROM signatures
		WHERE entity_id = $1
		ORDER BY signed_at DESC
	`, prescriptionID)
	if err != nil {
		return nil, fmt.Errorf("load prescription signatures: %w", err)
	}
	defer sigRows.Close()

	d.Signatures = []SignatureSummaryDTO{}
	for sigRows.Next() {
		var sig SignatureSummaryDTO
		if err := sigRows.Scan(
			&sig.ID, &sig.EntityType, &sig.SignerIIN, &sig.CertSerialNumber,
			&sig.SignedAt, &sig.OCSPStatus, &sig.VerificationStatus,
		); err != nil {
			return nil, fmt.Errorf("scan signature: %w", err)
		}
		d.Signatures = append(d.Signatures, sig)
	}
	if err := sigRows.Err(); err != nil {
		return nil, fmt.Errorf("iterate signatures: %w", err)
	}

	return &d, nil
}
