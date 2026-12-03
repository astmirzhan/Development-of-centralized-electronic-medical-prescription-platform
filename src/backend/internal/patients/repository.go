package patients

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Repository defines PostgreSQL queries for patient lookup and prescription history.
type Repository interface {
	GetByIIN(ctx context.Context, iin string) (*PatientProfileResponse, error)
	ListPrescriptionsByIIN(ctx context.Context, iin, status string, limit, offset int) (*PrescriptionHistoryResponse, error)
}

// PGRepository implements Repository backed by PostgreSQL 16.
type PGRepository struct {
	pool *pgxpool.Pool
}

// NewPGRepository constructs a PostgreSQL patients repository.
func NewPGRepository(pool *pgxpool.Pool) *PGRepository {
	return &PGRepository{pool: pool}
}

// GetByIIN returns a patient's profile and active allergies by 12-digit IIN.
func (r *PGRepository) GetByIIN(ctx context.Context, iin string) (*PatientProfileResponse, error) {
	var (
		resp PatientProfileResponse
		dob  time.Time
	)
	err := r.pool.QueryRow(ctx, `
		SELECT u.id, u.iin, u.phone, COALESCE(u.email, ''),
		       u.first_name, u.last_name, COALESCE(u.middle_name, ''), u.is_active,
		       pp.date_of_birth, pp.gender, COALESCE(pp.blood_group, ''), COALESCE(pp.emergency_contact, '')
		FROM users u
		JOIN patient_profiles pp ON pp.user_id = u.id
		WHERE u.iin = $1
	`, iin).Scan(
		&resp.ID, &resp.IIN, &resp.Phone, &resp.Email,
		&resp.FirstName, &resp.LastName, &resp.MiddleName, &resp.IsActive,
		&dob, &resp.Gender, &resp.BloodGroup, &resp.EmergencyContact,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrPatientNotFound
		}
		return nil, fmt.Errorf("lookup patient by iin: %w", err)
	}

	resp.DateOfBirth = dob.Format("2006-01-02")
	resp.AgeYears = calculateAgeYears(dob, time.Now().UTC())
	resp.Allergies = []AllergyDTO{}

	rows, err := r.pool.Query(ctx, `
		SELECT pa.id, pa.medicine_id, m.inn_name_ru, m.inn_name_en,
		       COALESCE(pa.reaction_description, ''), pa.created_at
		FROM patient_allergies pa
		JOIN medicines m ON m.id = pa.medicine_id
		WHERE pa.patient_id = $1
		ORDER BY m.inn_name_en ASC
	`, resp.ID)
	if err != nil {
		return nil, fmt.Errorf("query patient allergies: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var a AllergyDTO
		if err := rows.Scan(&a.ID, &a.MedicineID, &a.INNNameRU, &a.INNNameEN, &a.ReactionDescription, &a.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan patient allergy: %w", err)
		}
		resp.Allergies = append(resp.Allergies, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate patient allergies: %w", err)
	}

	return &resp, nil
}

// ListPrescriptionsByIIN returns paginated prescription history with batch-loaded items.
func (r *PGRepository) ListPrescriptionsByIIN(ctx context.Context, iin, status string, limit, offset int) (*PrescriptionHistoryResponse, error) {
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}

	var patientID uuid.UUID
	err := r.pool.QueryRow(ctx, `
		SELECT u.id
		FROM users u
		JOIN patient_profiles pp ON pp.user_id = u.id
		WHERE u.iin = $1
	`, iin).Scan(&patientID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrPatientNotFound
		}
		return nil, fmt.Errorf("resolve patient id: %w", err)
	}

	statusFilter := strings.TrimSpace(strings.ToLower(status))
	var total int
	if statusFilter == "" {
		err = r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM prescriptions WHERE patient_id = $1`, patientID).Scan(&total)
	} else {
		err = r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM prescriptions WHERE patient_id = $1 AND status::text = $2`, patientID, statusFilter).Scan(&total)
	}
	if err != nil {
		return nil, fmt.Errorf("count patient prescriptions: %w", err)
	}

	var (
		rows pgx.Rows
	)
	if statusFilter == "" {
		rows, err = r.pool.Query(ctx, `
			SELECT p.id, p.prescription_number, p.status::text,
			       ic.code, ic.name_ru,
			       p.doctor_id, TRIM(du.last_name || ' ' || du.first_name),
			       p.clinic_id, o.name,
			       p.valid_until, COALESCE(p.notes, ''), p.created_at
			FROM prescriptions p
			JOIN icd10_codes ic ON ic.id = p.diagnosis_id
			JOIN users du ON du.id = p.doctor_id
			JOIN organizations o ON o.id = p.clinic_id
			WHERE p.patient_id = $1
			ORDER BY p.created_at DESC
			LIMIT $2 OFFSET $3
		`, patientID, limit, offset)
	} else {
		rows, err = r.pool.Query(ctx, `
			SELECT p.id, p.prescription_number, p.status::text,
			       ic.code, ic.name_ru,
			       p.doctor_id, TRIM(du.last_name || ' ' || du.first_name),
			       p.clinic_id, o.name,
			       p.valid_until, COALESCE(p.notes, ''), p.created_at
			FROM prescriptions p
			JOIN icd10_codes ic ON ic.id = p.diagnosis_id
			JOIN users du ON du.id = p.doctor_id
			JOIN organizations o ON o.id = p.clinic_id
			WHERE p.patient_id = $1 AND p.status::text = $2
			ORDER BY p.created_at DESC
			LIMIT $3 OFFSET $4
		`, patientID, statusFilter, limit, offset)
	}
	if err != nil {
		return nil, fmt.Errorf("query patient prescriptions: %w", err)
	}
	defer rows.Close()

	entries := make([]PrescriptionHistoryEntry, 0)
	rxIDs := make([]uuid.UUID, 0)
	rxIndex := make(map[uuid.UUID]int)
	for rows.Next() {
		var e PrescriptionHistoryEntry
		if err := rows.Scan(
			&e.ID, &e.PrescriptionNumber, &e.Status,
			&e.ICD10Code, &e.ICD10NameRU,
			&e.DoctorID, &e.DoctorName,
			&e.ClinicID, &e.ClinicName,
			&e.ValidUntil, &e.Notes, &e.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan patient prescription: %w", err)
		}
		e.Items = []HistoryItemDTO{}
		rxIndex[e.ID] = len(entries)
		rxIDs = append(rxIDs, e.ID)
		entries = append(entries, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate patient prescriptions: %w", err)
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
			return nil, fmt.Errorf("batch load prescription items: %w", err)
		}
		defer itemRows.Close()

		for itemRows.Next() {
			var (
				it   HistoryItemDTO
				rxID uuid.UUID
			)
			if err := itemRows.Scan(
				&it.ID, &rxID, &it.MedicineFormID,
				&it.INNNameRU, &it.INNNameEN,
				&it.FormType, &it.DosageValue, &it.DosageUnit,
				&it.Frequency, &it.DurationDays, &it.QuantityPrescribed, &it.QuantityDispensed,
				&it.Status, &it.InstructionText,
			); err != nil {
				return nil, fmt.Errorf("scan prescription item: %w", err)
			}
			if idx, ok := rxIndex[rxID]; ok {
				entries[idx].Items = append(entries[idx].Items, it)
			}
		}
		if err := itemRows.Err(); err != nil {
			return nil, fmt.Errorf("iterate prescription items: %w", err)
		}
	}

	return &PrescriptionHistoryResponse{
		PatientIIN:    iin,
		PatientID:     patientID,
		Total:         total,
		Limit:         limit,
		Offset:        offset,
		Prescriptions: entries,
	}, nil
}

func calculateAgeYears(dob, now time.Time) int {
	years := now.Year() - dob.Year()
	if now.Month() < dob.Month() || (now.Month() == dob.Month() && now.Day() < dob.Day()) {
		years--
	}
	if years < 0 {
		return 0
	}
	return years
}
