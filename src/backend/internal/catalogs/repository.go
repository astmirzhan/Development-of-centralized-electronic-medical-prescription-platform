package catalogs

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Repository defines read queries for ICD-10 and medication catalogs.
type Repository interface {
	SearchICD10(ctx context.Context, query string, limit int) ([]ICD10Code, error)
	SearchMedications(ctx context.Context, query string, limit int) ([]Medication, error)
	SearchMedicationsWithOptions(ctx context.Context, query string, limit int, includeInactive bool) ([]Medication, error)
}

// PGRepository implements Repository backed by PostgreSQL 16.
type PGRepository struct {
	pool *pgxpool.Pool
}

// NewPGRepository constructs a PostgreSQL-backed catalogs repository.
func NewPGRepository(pool *pgxpool.Pool) *PGRepository {
	return &PGRepository{pool: pool}
}

// SearchICD10 performs prefix and trigram-indexed ILIKE autocomplete across code, name_ru, and name_kz.
func (r *PGRepository) SearchICD10(ctx context.Context, query string, limit int) ([]ICD10Code, error) {
	q := strings.TrimSpace(query)
	limit = clampLimit(limit, 20, 100)

	var (
		rowsSQL string
		args    []any
	)
	if q == "" {
		rowsSQL = `
			SELECT id, code, name_ru, name_kz
			FROM icd10_codes
			ORDER BY code ASC
			LIMIT $1
		`
		args = []any{limit}
	} else {
		pattern := "%" + q + "%"
		prefix := q + "%"
		rowsSQL = `
			SELECT id, code, name_ru, name_kz
			FROM icd10_codes
			WHERE code ILIKE $1 OR name_ru ILIKE $1 OR name_kz ILIKE $1
			ORDER BY
				CASE WHEN code ILIKE $2 THEN 0 WHEN name_ru ILIKE $2 THEN 1 ELSE 2 END,
				code ASC
			LIMIT $3
		`
		args = []any{pattern, prefix, limit}
	}

	rows, err := r.pool.Query(ctx, rowsSQL, args...)
	if err != nil {
		return nil, fmt.Errorf("search icd10: %w", err)
	}
	defer rows.Close()

	out := make([]ICD10Code, 0)
	for rows.Next() {
		var c ICD10Code
		if err := rows.Scan(&c.ID, &c.Code, &c.NameRU, &c.NameKZ); err != nil {
			return nil, fmt.Errorf("scan icd10: %w", err)
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate icd10: %w", err)
	}
	return out, nil
}

// SearchMedications searches active medicines by INN (RU/KZ/EN), ATC code, or trade brand name.
func (r *PGRepository) SearchMedications(ctx context.Context, query string, limit int) ([]Medication, error) {
	return r.SearchMedicationsWithOptions(ctx, query, limit, false)
}

// SearchMedicationsWithOptions searches medicines, optionally including hidden (is_active=false) entries,
// then batch-loads forms and brands with ANY($1) to prevent N+1 queries.
func (r *PGRepository) SearchMedicationsWithOptions(ctx context.Context, query string, limit int, includeInactive bool) ([]Medication, error) {
	q := strings.TrimSpace(query)
	limit = clampLimit(limit, 20, 100)

	medActiveFilter := "m.is_active = true"
	formActiveFilter := "AND is_active = true"
	if includeInactive {
		medActiveFilter = "true"
		formActiveFilter = ""
	}

	var (
		medSQL string
		args   []any
	)
	if q == "" {
		medSQL = `
			SELECT m.id, m.inn_name_ru, m.inn_name_kz, m.inn_name_en, COALESCE(m.atc_code, ''),
			       m.is_prescription_required, m.is_antibiotic, m.is_narcotic, m.is_active
			FROM medicines m
			WHERE ` + medActiveFilter + `
			ORDER BY m.inn_name_en ASC
			LIMIT $1
		`
		args = []any{limit}
	} else {
		pattern := "%" + q + "%"
		prefix := q + "%"
		medSQL = `
			SELECT m.id, m.inn_name_ru, m.inn_name_kz, m.inn_name_en, COALESCE(m.atc_code, ''),
			       m.is_prescription_required, m.is_antibiotic, m.is_narcotic, m.is_active
			FROM medicines m
			WHERE ` + medActiveFilter + `
			  AND (
			       m.inn_name_ru ILIKE $1
			    OR m.inn_name_kz ILIKE $1
			    OR m.inn_name_en ILIKE $1
			    OR COALESCE(m.atc_code, '') ILIKE $1
			    OR EXISTS (
					SELECT 1
					FROM medicine_forms mf
					JOIN medicine_brands mb ON mb.medicine_form_id = mf.id
					WHERE mf.medicine_id = m.id
					  AND mb.trade_name ILIKE $1
			    )
			  )
			ORDER BY
				CASE WHEN m.inn_name_en ILIKE $2 OR m.inn_name_ru ILIKE $2 THEN 0 ELSE 1 END,
				m.inn_name_en ASC
			LIMIT $3
		`
		args = []any{pattern, prefix, limit}
	}

	rows, err := r.pool.Query(ctx, medSQL, args...)
	if err != nil {
		return nil, fmt.Errorf("search medications: %w", err)
	}
	defer rows.Close()

	meds := make([]Medication, 0)
	medIDs := make([]uuid.UUID, 0)
	medIndex := make(map[uuid.UUID]int)
	for rows.Next() {
		var m Medication
		if err := rows.Scan(
			&m.ID, &m.INNNameRU, &m.INNNameKZ, &m.INNNameEN, &m.ATCCode,
			&m.IsPrescriptionRequired, &m.IsAntibiotic, &m.IsNarcotic, &m.IsActive,
		); err != nil {
			return nil, fmt.Errorf("scan medication: %w", err)
		}
		m.Forms = []MedicationForm{}
		medIndex[m.ID] = len(meds)
		medIDs = append(medIDs, m.ID)
		meds = append(meds, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate medications: %w", err)
	}
	if len(meds) == 0 {
		return meds, nil
	}

	// Batch-load all forms for matched medicines.
	formRows, err := r.pool.Query(ctx, `
		SELECT id, medicine_id, form_type, dosage_value::float8, dosage_unit, package_quantity, is_active
		FROM medicine_forms
		WHERE medicine_id = ANY($1) `+formActiveFilter+`
		ORDER BY form_type ASC, dosage_value ASC
	`, medIDs)
	if err != nil {
		return nil, fmt.Errorf("batch load medicine_forms: %w", err)
	}
	defer formRows.Close()

	formIDs := make([]uuid.UUID, 0)
	formsByID := make(map[uuid.UUID]*MedicationForm)
	formsOrder := make([]*MedicationForm, 0)
	for formRows.Next() {
		var f MedicationForm
		if err := formRows.Scan(&f.ID, &f.MedicineID, &f.FormType, &f.DosageValue, &f.DosageUnit, &f.PackageQuantity, &f.IsActive); err != nil {
			return nil, fmt.Errorf("scan medicine_form: %w", err)
		}
		f.Brands = []MedicationBrand{}
		formCopy := f
		formIDs = append(formIDs, f.ID)
		formsByID[f.ID] = &formCopy
		formsOrder = append(formsOrder, &formCopy)
	}
	if err := formRows.Err(); err != nil {
		return nil, fmt.Errorf("iterate medicine_forms: %w", err)
	}

	if len(formIDs) > 0 {
		brandRows, err := r.pool.Query(ctx, `
			SELECT id, medicine_form_id, trade_name, manufacturer, country, reg_number
			FROM medicine_brands
			WHERE medicine_form_id = ANY($1)
			ORDER BY trade_name ASC
		`, formIDs)
		if err != nil {
			return nil, fmt.Errorf("batch load medicine_brands: %w", err)
		}
		defer brandRows.Close()

		for brandRows.Next() {
			var (
				b      MedicationBrand
				formID uuid.UUID
			)
			if err := brandRows.Scan(&b.ID, &formID, &b.TradeName, &b.Manufacturer, &b.Country, &b.RegNumber); err != nil {
				return nil, fmt.Errorf("scan medicine_brand: %w", err)
			}
			if formPtr, ok := formsByID[formID]; ok {
				formPtr.Brands = append(formPtr.Brands, b)
			}
		}
		if err := brandRows.Err(); err != nil {
			return nil, fmt.Errorf("iterate medicine_brands: %w", err)
		}
	}

	for _, f := range formsOrder {
		if idx, ok := medIndex[f.MedicineID]; ok {
			meds[idx].Forms = append(meds[idx].Forms, *f)
		}
	}

	return meds, nil
}

func clampLimit(limit, def, max int) int {
	if limit <= 0 {
		return def
	}
	if limit > max {
		return max
	}
	return limit
}
