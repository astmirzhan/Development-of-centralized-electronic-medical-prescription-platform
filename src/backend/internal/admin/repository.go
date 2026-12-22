package admin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/xjam-byte/erx-platform/backend/internal/database"
)

// Repository defines PostgreSQL persistence operations for administrative endpoints.
type Repository interface {
	Pool() *pgxpool.Pool
	WithTx(ctx context.Context, fn func(pgx.Tx) error) error
	QueryAuditLogs(ctx context.Context, filter AuditLogFilter) (*AuditLogListResponse, error)
	ListUsers(ctx context.Context, filter UserFilter) (*UserListResponse, error)
	CreateUserTx(ctx context.Context, tx pgx.Tx, userID, adminID uuid.UUID, req CreateUserRequest, pwHash string) (*AdminUserDTO, error)
	UpdateUserStatusTx(ctx context.Context, tx pgx.Tx, userID uuid.UUID, isActive bool) (*AdminUserDTO, error)
	UpdateUserRolesTx(ctx context.Context, tx pgx.Tx, userID, adminID uuid.UUID, roles []string, verified bool) (*AdminUserDTO, error)
	CreateMedicationTx(ctx context.Context, tx pgx.Tx, medID uuid.UUID, req CreateMedicationRequest) (*MedicationDTO, error)
	UpdateMedicationTx(ctx context.Context, tx pgx.Tx, medID uuid.UUID, req UpdateMedicationRequest) (*MedicationDTO, error)
}

// PGRepository implements Repository backed by PostgreSQL 16.
type PGRepository struct {
	pool *pgxpool.Pool
}

// NewPGRepository constructs an admin PostgreSQL repository.
func NewPGRepository(pool *pgxpool.Pool) *PGRepository {
	return &PGRepository{pool: pool}
}

// Pool exposes the underlying pgxpool.Pool (used for hash-chain verification).
func (r *PGRepository) Pool() *pgxpool.Pool {
	return r.pool
}

// WithTx runs fn inside a PostgreSQL transaction.
func (r *PGRepository) WithTx(ctx context.Context, fn func(pgx.Tx) error) error {
	return database.WithTx(ctx, r.pool, fn)
}

// QueryAuditLogs queries audit_logs with optional action, actor, entity_type, and time-range filters.
func (r *PGRepository) QueryAuditLogs(ctx context.Context, filter AuditLogFilter) (*AuditLogListResponse, error) {
	where := make([]string, 0, 5)
	args := make([]any, 0, 7)
	nextArg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}

	if filter.Action != "" {
		where = append(where, "a.action = "+nextArg(filter.Action))
	}
	if filter.ActorID != nil {
		where = append(where, "a.actor_id = "+nextArg(*filter.ActorID))
	}
	if filter.EntityType != "" {
		where = append(where, "a.entity_type = "+nextArg(filter.EntityType))
	}
	if filter.From != nil {
		where = append(where, "a.created_at >= "+nextArg(filter.From.UTC()))
	}
	if filter.To != nil {
		where = append(where, "a.created_at <= "+nextArg(filter.To.UTC()))
	}

	whereClause := ""
	if len(where) > 0 {
		whereClause = "WHERE " + strings.Join(where, " AND ")
	}

	var total int
	if err := r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM audit_logs a `+whereClause, args...).Scan(&total); err != nil {
		return nil, fmt.Errorf("count audit logs: %w", err)
	}

	limitPH := nextArg(filter.Limit)
	offsetPH := nextArg(filter.Offset)

	rows, err := r.pool.Query(ctx, `
		SELECT a.id, COALESCE(a.prev_record_hash, ''), a.record_hash,
		       a.actor_id, COALESCE(u.iin, ''), COALESCE(TRIM(u.last_name || ' ' || u.first_name), ''),
		       a.action, a.entity_type, a.entity_id, a.payload,
		       COALESCE(a.ip_address, ''), COALESCE(a.user_agent, ''), a.created_at
		FROM audit_logs a
		LEFT JOIN users u ON u.id = a.actor_id
		`+whereClause+`
		ORDER BY a.id DESC
		LIMIT `+limitPH+` OFFSET `+offsetPH, args...)
	if err != nil {
		return nil, fmt.Errorf("query audit logs: %w", err)
	}
	defer rows.Close()

	logs := make([]AuditLogDTO, 0)
	for rows.Next() {
		var (
			item    AuditLogDTO
			payload []byte
		)
		if err := rows.Scan(
			&item.ID, &item.PrevRecordHash, &item.RecordHash,
			&item.ActorID, &item.ActorIIN, &item.ActorName,
			&item.Action, &item.EntityType, &item.EntityID, &payload,
			&item.IPAddress, &item.UserAgent, &item.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan audit log: %w", err)
		}
		if len(payload) > 0 {
			item.Payload = json.RawMessage(payload)
		}
		logs = append(logs, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate audit logs: %w", err)
	}

	return &AuditLogListResponse{
		Total:  total,
		Limit:  filter.Limit,
		Offset: filter.Offset,
		Logs:   logs,
	}, nil
}

// ListUsers returns paginated user accounts with their roles.
func (r *PGRepository) ListUsers(ctx context.Context, filter UserFilter) (*UserListResponse, error) {
	where := make([]string, 0, 2)
	args := make([]any, 0, 4)
	nextArg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}

	if filter.Role != "" {
		where = append(where, `EXISTS (
			SELECT 1 FROM user_roles ur
			JOIN roles ro ON ro.id = ur.role_id
			WHERE ur.user_id = u.id AND ro.name = `+nextArg(filter.Role)+`
		)`)
	}
	if filter.Query != "" {
		pat := "%" + filter.Query + "%"
		ph := nextArg(pat)
		where = append(where, `(u.iin ILIKE `+ph+` OR u.first_name ILIKE `+ph+` OR u.last_name ILIKE `+ph+` OR u.phone ILIKE `+ph+` OR COALESCE(u.email, '') ILIKE `+ph+`)`)
	}

	whereClause := ""
	if len(where) > 0 {
		whereClause = "WHERE " + strings.Join(where, " AND ")
	}

	var total int
	if err := r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM users u `+whereClause, args...).Scan(&total); err != nil {
		return nil, fmt.Errorf("count users: %w", err)
	}

	limitPH := nextArg(filter.Limit)
	offsetPH := nextArg(filter.Offset)

	rows, err := r.pool.Query(ctx, `
		SELECT u.id, u.iin, u.phone, COALESCE(u.email, ''),
		       u.first_name, u.last_name, COALESCE(u.middle_name, ''),
		       u.is_active, u.created_at, u.updated_at,
		       COALESCE(
		           (SELECT ARRAY_AGG(ro.name ORDER BY ro.name)
		            FROM user_roles ur
		            JOIN roles ro ON ro.id = ur.role_id
		            WHERE ur.user_id = u.id),
		           ARRAY[]::text[]
		       )
		FROM users u
		`+whereClause+`
		ORDER BY u.created_at DESC, u.iin ASC
		LIMIT `+limitPH+` OFFSET `+offsetPH, args...)
	if err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}
	defer rows.Close()

	users := make([]AdminUserDTO, 0)
	for rows.Next() {
		var u AdminUserDTO
		if err := rows.Scan(
			&u.ID, &u.IIN, &u.Phone, &u.Email,
			&u.FirstName, &u.LastName, &u.MiddleName,
			&u.IsActive, &u.CreatedAt, &u.UpdatedAt,
			&u.Roles,
		); err != nil {
			return nil, fmt.Errorf("scan user: %w", err)
		}
		users = append(users, u)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate users: %w", err)
	}

	return &UserListResponse{
		Total:  total,
		Limit:  filter.Limit,
		Offset: filter.Offset,
		Users:  users,
	}, nil
}

// CreateUserTx inserts a user account and attaches verified roles inside tx.
func (r *PGRepository) CreateUserTx(ctx context.Context, tx pgx.Tx, userID, adminID uuid.UUID, req CreateUserRequest, pwHash string) (*AdminUserDTO, error) {
	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO users (id, iin, phone, email, password_hash, first_name, last_name, middle_name, is_active)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	`, userID, req.IIN, req.Phone, nullStr(req.Email), pwHash, req.FirstName, req.LastName, nullStr(req.MiddleName), isActive); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, ErrDuplicateUser
		}
		return nil, fmt.Errorf("insert user: %w", err)
	}

	if err := assignRolesTx(ctx, tx, userID, adminID, req.Roles, true); err != nil {
		return nil, err
	}
	if err := insertProfilesTx(ctx, tx, userID, req); err != nil {
		return nil, err
	}
	return loadAdminUserTx(ctx, tx, userID)
}

func insertProfilesTx(ctx context.Context, tx pgx.Tx, userID uuid.UUID, req CreateUserRequest) error {
	if p := req.DoctorProfile; p != nil {
		if _, err := tx.Exec(ctx, `
			INSERT INTO doctor_profiles (user_id, license_number, specialization, is_verified)
			VALUES ($1, $2, $3, true)
		`, userID, p.LicenseNumber, p.Specialization); err != nil {
			return profileInsertError("doctor", err)
		}
	}
	if p := req.PharmacistProfile; p != nil {
		if _, err := tx.Exec(ctx, `
			INSERT INTO pharmacist_profiles (user_id, pharmacy_id, specialist_cert_number, is_verified)
			VALUES ($1, $2, $3, true)
		`, userID, p.PharmacyID, p.SpecialistCertNumber); err != nil {
			return profileInsertError("pharmacist", err)
		}
	}
	if p := req.PatientProfile; p != nil {
		if _, err := tx.Exec(ctx, `
			INSERT INTO patient_profiles (user_id, date_of_birth, gender, blood_group, emergency_contact)
			VALUES ($1, $2::date, $3, $4, $5)
		`, userID, p.DateOfBirth, p.Gender, nullStr(p.BloodGroup), nullStr(p.EmergencyContact)); err != nil {
			return profileInsertError("patient", err)
		}
	}
	return nil
}

func profileInsertError(kind string, err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505":
			return ErrDuplicateUser
		case "23503", "22001":
			return ErrInvalidAdminInput
		}
	}
	return fmt.Errorf("insert %s profile: %w", kind, err)
}

// UpdateUserStatusTx updates users.is_active and revokes active refresh tokens on deactivation.
func (r *PGRepository) UpdateUserStatusTx(ctx context.Context, tx pgx.Tx, userID uuid.UUID, isActive bool) (*AdminUserDTO, error) {
	tag, err := tx.Exec(ctx, `
		UPDATE users SET is_active = $2, updated_at = NOW() WHERE id = $1
	`, userID, isActive)
	if err != nil {
		return nil, fmt.Errorf("update user status: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return nil, ErrUserNotFound
	}
	if !isActive {
		if _, err := tx.Exec(ctx, `
			UPDATE refresh_tokens SET revoked_at = NOW()
			WHERE user_id = $1 AND revoked_at IS NULL
		`, userID); err != nil {
			return nil, fmt.Errorf("revoke refresh tokens on deactivation: %w", err)
		}
	}
	return loadAdminUserTx(ctx, tx, userID)
}

// UpdateUserRolesTx replaces a user's roles atomically inside tx.
func (r *PGRepository) UpdateUserRolesTx(ctx context.Context, tx pgx.Tx, userID, adminID uuid.UUID, roles []string, verified bool) (*AdminUserDTO, error) {
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE id = $1)`, userID).Scan(&exists); err != nil {
		return nil, fmt.Errorf("check user exists: %w", err)
	}
	if !exists {
		return nil, ErrUserNotFound
	}

	if _, err := tx.Exec(ctx, `DELETE FROM user_roles WHERE user_id = $1`, userID); err != nil {
		return nil, fmt.Errorf("clear user roles: %w", err)
	}
	if err := assignRolesTx(ctx, tx, userID, adminID, roles, verified); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE users SET updated_at = NOW() WHERE id = $1`, userID); err != nil {
		return nil, fmt.Errorf("touch user updated_at: %w", err)
	}
	return loadAdminUserTx(ctx, tx, userID)
}

func assignRolesTx(ctx context.Context, tx pgx.Tx, userID, adminID uuid.UUID, roles []string, verified bool) error {
	for _, roleName := range roles {
		var roleID int
		err := tx.QueryRow(ctx, `SELECT id FROM roles WHERE name = $1`, roleName).Scan(&roleID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrUnknownRole
			}
			return fmt.Errorf("lookup role %s: %w", roleName, err)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO user_roles (user_id, role_id, is_verified, verified_at, verified_by)
			VALUES ($1, $2, $3, CASE WHEN $3 THEN NOW() ELSE NULL END, CASE WHEN $3 THEN $4::uuid ELSE NULL END)
			ON CONFLICT (user_id, role_id) DO UPDATE
			SET is_verified = EXCLUDED.is_verified,
			    verified_at = EXCLUDED.verified_at,
			    verified_by = EXCLUDED.verified_by
		`, userID, roleID, verified, adminID); err != nil {
			return fmt.Errorf("assign role %s: %w", roleName, err)
		}
	}
	return nil
}

func loadAdminUserTx(ctx context.Context, tx pgx.Tx, userID uuid.UUID) (*AdminUserDTO, error) {
	var u AdminUserDTO
	err := tx.QueryRow(ctx, `
		SELECT u.id, u.iin, u.phone, COALESCE(u.email, ''),
		       u.first_name, u.last_name, COALESCE(u.middle_name, ''),
		       u.is_active, u.created_at, u.updated_at,
		       COALESCE(
		           (SELECT ARRAY_AGG(ro.name ORDER BY ro.name)
		            FROM user_roles ur
		            JOIN roles ro ON ro.id = ur.role_id
		            WHERE ur.user_id = u.id),
		           ARRAY[]::text[]
		       )
		FROM users u
		WHERE u.id = $1
	`, userID).Scan(
		&u.ID, &u.IIN, &u.Phone, &u.Email,
		&u.FirstName, &u.LastName, &u.MiddleName,
		&u.IsActive, &u.CreatedAt, &u.UpdatedAt,
		&u.Roles,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrUserNotFound
		}
		return nil, fmt.Errorf("load admin user: %w", err)
	}
	return &u, nil
}

// CreateMedicationTx inserts a new INN medicine and optional forms/brands.
func (r *PGRepository) CreateMedicationTx(ctx context.Context, tx pgx.Tx, medID uuid.UUID, req CreateMedicationRequest) (*MedicationDTO, error) {
	rxReq := true
	if req.IsPrescriptionRequired != nil {
		rxReq = *req.IsPrescriptionRequired
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO medicines (id, inn_name_ru, inn_name_kz, inn_name_en, atc_code, is_prescription_required, is_antibiotic, is_narcotic)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`, medID, req.INNNameRU, req.INNNameKZ, req.INNNameEN, nullStr(req.ATCCode), rxReq, req.IsAntibiotic, req.IsNarcotic); err != nil {
		return nil, fmt.Errorf("insert medicine: %w", err)
	}

	if err := insertMedicationFormsTx(ctx, tx, medID, req.Forms); err != nil {
		return nil, err
	}
	return loadMedicationTx(ctx, tx, medID)
}

// UpdateMedicationTx updates INN medicine metadata and optionally appends forms/brands.
func (r *PGRepository) UpdateMedicationTx(ctx context.Context, tx pgx.Tx, medID uuid.UUID, req UpdateMedicationRequest) (*MedicationDTO, error) {
	tag, err := tx.Exec(ctx, `
		UPDATE medicines
		SET inn_name_ru = COALESCE($2, inn_name_ru),
		    inn_name_kz = COALESCE($3, inn_name_kz),
		    inn_name_en = COALESCE($4, inn_name_en),
		    atc_code = COALESCE($5, atc_code),
		    is_prescription_required = COALESCE($6, is_prescription_required),
		    is_antibiotic = COALESCE($7, is_antibiotic),
		    is_narcotic = COALESCE($8, is_narcotic)
		WHERE id = $1
	`, medID, req.INNNameRU, req.INNNameKZ, req.INNNameEN, req.ATCCode, req.IsPrescriptionRequired, req.IsAntibiotic, req.IsNarcotic)
	if err != nil {
		return nil, fmt.Errorf("update medicine: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return nil, ErrMedicationNotFound
	}

	if err := insertMedicationFormsTx(ctx, tx, medID, req.AddForms); err != nil {
		return nil, err
	}
	return loadMedicationTx(ctx, tx, medID)
}

func insertMedicationFormsTx(ctx context.Context, tx pgx.Tx, medID uuid.UUID, forms []MedicationFormInput) error {
	for _, f := range forms {
		formID := uuid.New()
		if _, err := tx.Exec(ctx, `
			INSERT INTO medicine_forms (id, medicine_id, form_type, dosage_value, dosage_unit, package_quantity)
			VALUES ($1, $2, $3, $4, $5, $6)
		`, formID, medID, f.FormType, f.DosageValue, f.DosageUnit, f.PackageQuantity); err != nil {
			return fmt.Errorf("insert medicine form: %w", err)
		}
		for _, b := range f.Brands {
			if _, err := tx.Exec(ctx, `
				INSERT INTO medicine_brands (id, medicine_form_id, trade_name, manufacturer, country, reg_number)
				VALUES ($1, $2, $3, $4, $5, $6)
			`, uuid.New(), formID, b.TradeName, b.Manufacturer, b.Country, b.RegNumber); err != nil {
				return fmt.Errorf("insert medicine brand: %w", err)
			}
		}
	}
	return nil
}

func loadMedicationTx(ctx context.Context, tx pgx.Tx, medID uuid.UUID) (*MedicationDTO, error) {
	var m MedicationDTO
	err := tx.QueryRow(ctx, `
		SELECT id, inn_name_ru, inn_name_kz, inn_name_en, COALESCE(atc_code, ''),
		       is_prescription_required, is_antibiotic, is_narcotic, created_at
		FROM medicines
		WHERE id = $1
	`, medID).Scan(
		&m.ID, &m.INNNameRU, &m.INNNameKZ, &m.INNNameEN, &m.ATCCode,
		&m.IsPrescriptionRequired, &m.IsAntibiotic, &m.IsNarcotic, &m.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrMedicationNotFound
		}
		return nil, fmt.Errorf("load medication: %w", err)
	}

	formRows, err := tx.Query(ctx, `
		SELECT id, form_type, dosage_value::float8, dosage_unit, package_quantity
		FROM medicine_forms
		WHERE medicine_id = $1
		ORDER BY form_type ASC, dosage_value ASC
	`, medID)
	if err != nil {
		return nil, fmt.Errorf("load medication forms: %w", err)
	}
	defer formRows.Close()

	m.Forms = []MedicationFormDTO{}
	formIDs := make([]uuid.UUID, 0)
	formIdx := make(map[uuid.UUID]int)
	for formRows.Next() {
		var f MedicationFormDTO
		if err := formRows.Scan(&f.ID, &f.FormType, &f.DosageValue, &f.DosageUnit, &f.PackageQuantity); err != nil {
			return nil, fmt.Errorf("scan form: %w", err)
		}
		f.Brands = []MedicationBrandDTO{}
		formIdx[f.ID] = len(m.Forms)
		formIDs = append(formIDs, f.ID)
		m.Forms = append(m.Forms, f)
	}
	if err := formRows.Err(); err != nil {
		return nil, fmt.Errorf("iterate forms: %w", err)
	}

	if len(formIDs) > 0 {
		brandRows, err := tx.Query(ctx, `
			SELECT id, medicine_form_id, trade_name, manufacturer, country, reg_number
			FROM medicine_brands
			WHERE medicine_form_id = ANY($1)
			ORDER BY trade_name ASC
		`, formIDs)
		if err != nil {
			return nil, fmt.Errorf("load brands: %w", err)
		}
		defer brandRows.Close()

		for brandRows.Next() {
			var (
				b      MedicationBrandDTO
				formID uuid.UUID
			)
			if err := brandRows.Scan(&b.ID, &formID, &b.TradeName, &b.Manufacturer, &b.Country, &b.RegNumber); err != nil {
				return nil, fmt.Errorf("scan brand: %w", err)
			}
			if idx, ok := formIdx[formID]; ok {
				m.Forms[idx].Brands = append(m.Forms[idx].Brands, b)
			}
		}
		if err := brandRows.Err(); err != nil {
			return nil, fmt.Errorf("iterate brands: %w", err)
		}
	}

	return &m, nil
}

func nullStr(s string) *string {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}
