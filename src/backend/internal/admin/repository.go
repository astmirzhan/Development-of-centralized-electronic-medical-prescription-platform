package admin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/xjam-byte/erx-platform/backend/internal/auth"
	"github.com/xjam-byte/erx-platform/backend/internal/database"
)

// Repository defines PostgreSQL persistence operations for administrative endpoints.
type Repository interface {
	Pool() *pgxpool.Pool
	WithTx(ctx context.Context, fn func(pgx.Tx) error) error
	QueryAuditLogs(ctx context.Context, filter AuditLogFilter) (*AuditLogListResponse, error)
	ListOrganizations(ctx context.Context, orgType string) (*OrganizationListResponse, error)
	ListUsers(ctx context.Context, filter UserFilter) (*UserListResponse, error)
	CreateUserTx(ctx context.Context, tx pgx.Tx, userID, adminID uuid.UUID, req CreateUserRequest, pwHash string) (*AdminUserDTO, error)
	UpdateUserStatusTx(ctx context.Context, tx pgx.Tx, userID uuid.UUID, isActive bool) (*AdminUserDTO, error)
	UpdateUserRolesTx(ctx context.Context, tx pgx.Tx, userID, adminID uuid.UUID, req UpdateUserRolesRequest, verified bool) (*AdminUserDTO, []string, error)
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

// ListOrganizations lists clinic and/or pharmacy organizations for admin binding dropdowns (B-03).
func (r *PGRepository) ListOrganizations(ctx context.Context, orgType string) (*OrganizationListResponse, error) {
	var (
		rows pgx.Rows
		err  error
	)
	if orgType == "" {
		rows, err = r.pool.Query(ctx, `
			SELECT id, bin, name, org_type::text, address, COALESCE(phone, ''), COALESCE(license_number, ''), is_verified
			FROM organizations
			ORDER BY org_type ASC, name ASC
		`)
	} else {
		rows, err = r.pool.Query(ctx, `
			SELECT id, bin, name, org_type::text, address, COALESCE(phone, ''), COALESCE(license_number, ''), is_verified
			FROM organizations
			WHERE org_type::text = $1
			ORDER BY name ASC
		`, orgType)
	}
	if err != nil {
		return nil, fmt.Errorf("list organizations: %w", err)
	}
	defer rows.Close()

	orgs := make([]OrganizationDTO, 0)
	for rows.Next() {
		var o OrganizationDTO
		if err := rows.Scan(&o.ID, &o.BIN, &o.Name, &o.OrgType, &o.Address, &o.Phone, &o.LicenseNumber, &o.IsVerified); err != nil {
			return nil, fmt.Errorf("scan organization: %w", err)
		}
		orgs = append(orgs, o)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate organizations: %w", err)
	}
	return &OrganizationListResponse{
		Total:         len(orgs),
		Organizations: orgs,
	}, nil
}

// ListUsers returns paginated user accounts with their roles and clinician metadata (B-09, B-18).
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
		where = append(where, `(
			u.iin ILIKE `+ph+`
			OR u.first_name ILIKE `+ph+`
			OR u.last_name ILIKE `+ph+`
			OR COALESCE(u.middle_name, '') ILIKE `+ph+`
			OR CONCAT_WS(' ', u.last_name, u.first_name, NULLIF(u.middle_name, '')) ILIKE `+ph+`
			OR CONCAT_WS(' ', u.first_name, u.last_name, NULLIF(u.middle_name, '')) ILIKE `+ph+`
			OR u.phone ILIKE `+ph+`
			OR COALESCE(u.email, '') ILIKE `+ph+`
		)`)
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
		       ),
		       COALESCE(pp.pharmacy_id, dc.clinic_id),
		       COALESCE(org.name, ''),
		       COALESCE(dp.license_number, ''),
		       COALESCE(dp.specialization, ''),
		       COALESCE(pp.specialist_cert_number, '')
		FROM users u
		LEFT JOIN doctor_profiles dp ON dp.user_id = u.id
		LEFT JOIN LATERAL (
			SELECT clinic_id FROM doctor_clinics
			WHERE doctor_id = u.id
			ORDER BY is_primary DESC, created_at ASC
			LIMIT 1
		) dc ON true
		LEFT JOIN pharmacist_profiles pp ON pp.user_id = u.id
		LEFT JOIN organizations org ON org.id = COALESCE(pp.pharmacy_id, dc.clinic_id)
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
			&u.OrganizationID, &u.OrganizationName,
			&u.LicenseNumber, &u.Specialization, &u.SpecialistCertNumber,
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
	if err := insertProfilesTx(ctx, tx, userID, req.DoctorProfile, req.PharmacistProfile, req.PatientProfile); err != nil {
		return nil, err
	}
	return loadAdminUserTx(ctx, tx, userID)
}

func insertProfilesTx(ctx context.Context, tx pgx.Tx, userID uuid.UUID, doc *DoctorProfileInput, pharm *PharmacistProfileInput, pat *PatientProfileInput) error {
	if doc != nil {
		var orgExists bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (SELECT 1 FROM organizations WHERE id = $1 AND org_type = 'clinic')
		`, doc.ClinicID).Scan(&orgExists); err != nil {
			return fmt.Errorf("verify clinic organization: %w", err)
		}
		if !orgExists {
			return ErrInvalidAdminInput
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO doctor_profiles (user_id, license_number, specialization, is_verified)
			VALUES ($1, $2, $3, true)
			ON CONFLICT (user_id) DO UPDATE
			SET license_number = EXCLUDED.license_number,
			    specialization = EXCLUDED.specialization,
			    is_verified = true
		`, userID, doc.LicenseNumber, doc.Specialization); err != nil {
			return profileInsertError("doctor", err)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO doctor_clinics (doctor_id, clinic_id, is_primary)
			VALUES ($1, $2, true)
			ON CONFLICT (doctor_id, clinic_id) DO UPDATE SET is_primary = true
		`, userID, doc.ClinicID); err != nil {
			return profileInsertError("doctor_clinic", err)
		}
	}
	if pharm != nil {
		var orgExists bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (SELECT 1 FROM organizations WHERE id = $1 AND org_type = 'pharmacy')
		`, pharm.PharmacyID).Scan(&orgExists); err != nil {
			return fmt.Errorf("verify pharmacy organization: %w", err)
		}
		if !orgExists {
			return ErrInvalidAdminInput
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO pharmacist_profiles (user_id, pharmacy_id, specialist_cert_number, is_verified)
			VALUES ($1, $2, $3, true)
			ON CONFLICT (user_id) DO UPDATE
			SET pharmacy_id = EXCLUDED.pharmacy_id,
			    specialist_cert_number = EXCLUDED.specialist_cert_number,
			    is_verified = true
		`, userID, pharm.PharmacyID, pharm.SpecialistCertNumber); err != nil {
			return profileInsertError("pharmacist", err)
		}
	}
	if pat != nil {
		if _, err := tx.Exec(ctx, `
			INSERT INTO patient_profiles (user_id, date_of_birth, gender, blood_group, emergency_contact)
			VALUES ($1, $2::date, $3, $4, $5)
			ON CONFLICT (user_id) DO UPDATE
			SET date_of_birth = EXCLUDED.date_of_birth,
			    gender = EXCLUDED.gender,
			    blood_group = EXCLUDED.blood_group,
			    emergency_contact = EXCLUDED.emergency_contact
		`, userID, pat.DateOfBirth, pat.Gender, nullStr(pat.BloodGroup), nullStr(pat.EmergencyContact)); err != nil {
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
// Refuses to deactivate the last active administrator (B-24).
func (r *PGRepository) UpdateUserStatusTx(ctx context.Context, tx pgx.Tx, userID uuid.UUID, isActive bool) (*AdminUserDTO, error) {
	if !isActive {
		var isTargetActiveAdmin bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM users u
				JOIN user_roles ur ON ur.user_id = u.id
				JOIN roles ro ON ro.id = ur.role_id
				WHERE u.id = $1 AND u.is_active = true AND ro.name = 'admin' AND ur.is_verified = true
			)
		`, userID).Scan(&isTargetActiveAdmin); err != nil {
			return nil, fmt.Errorf("check target admin status: %w", err)
		}
		if isTargetActiveAdmin {
			activeAdmins, err := countActiveAdminsTx(ctx, tx)
			if err != nil {
				return nil, err
			}
			if activeAdmins <= 1 {
				return nil, ErrLastActiveAdmin
			}
		}
	}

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

func countActiveAdminsTx(ctx context.Context, tx pgx.Tx) (int, error) {
	var count int
	if err := tx.QueryRow(ctx, `
		SELECT COUNT(DISTINCT u.id)
		FROM users u
		JOIN user_roles ur ON ur.user_id = u.id
		JOIN roles ro ON ro.id = ur.role_id
		WHERE u.is_active = true AND ro.name = 'admin' AND ur.is_verified = true
	`).Scan(&count); err != nil {
		return 0, fmt.Errorf("count active admins: %w", err)
	}
	return count, nil
}

// UpdateUserRolesTx replaces a user's roles atomically inside tx, enforcing role profiles (B-23)
// and protecting the last active administrator (B-24). Returns updated user and previous roles (B-29).
func (r *PGRepository) UpdateUserRolesTx(ctx context.Context, tx pgx.Tx, userID, adminID uuid.UUID, req UpdateUserRolesRequest, verified bool) (*AdminUserDTO, []string, error) {
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE id = $1)`, userID).Scan(&exists); err != nil {
		return nil, nil, fmt.Errorf("check user exists: %w", err)
	}
	if !exists {
		return nil, nil, ErrUserNotFound
	}

	var prevRoles []string
	if err := tx.QueryRow(ctx, `
		SELECT COALESCE(
			(SELECT ARRAY_AGG(ro.name ORDER BY ro.name)
			 FROM user_roles ur
			 JOIN roles ro ON ro.id = ur.role_id
			 WHERE ur.user_id = $1),
			ARRAY[]::text[]
		)
	`, userID).Scan(&prevRoles); err != nil {
		return nil, nil, fmt.Errorf("load previous roles: %w", err)
	}

	if slices.Contains(prevRoles, auth.RoleAdmin) && (!slices.Contains(req.Roles, auth.RoleAdmin) || !verified) {
		activeAdmins, err := countActiveAdminsTx(ctx, tx)
		if err != nil {
			return nil, nil, err
		}
		if activeAdmins <= 1 {
			return nil, nil, ErrLastActiveAdmin
		}
	}

	if err := insertProfilesTx(ctx, tx, userID, req.DoctorProfile, req.PharmacistProfile, req.PatientProfile); err != nil {
		return nil, nil, err
	}

	// Verify required role profiles exist for all assigned roles (B-23).
	if slices.Contains(req.Roles, auth.RoleDoctor) {
		var ok bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM doctor_profiles dp
				JOIN doctor_clinics dc ON dc.doctor_id = dp.user_id
				WHERE dp.user_id = $1
			)
		`, userID).Scan(&ok); err != nil {
			return nil, nil, fmt.Errorf("check doctor profile: %w", err)
		}
		if !ok {
			return nil, nil, ErrInvalidAdminInput
		}
	}
	if slices.Contains(req.Roles, auth.RolePharmacist) {
		var ok bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pharmacist_profiles WHERE user_id = $1)`, userID).Scan(&ok); err != nil {
			return nil, nil, fmt.Errorf("check pharmacist profile: %w", err)
		}
		if !ok {
			return nil, nil, ErrInvalidAdminInput
		}
	}
	if slices.Contains(req.Roles, auth.RolePatient) {
		var ok bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM patient_profiles WHERE user_id = $1)`, userID).Scan(&ok); err != nil {
			return nil, nil, fmt.Errorf("check patient profile: %w", err)
		}
		if !ok {
			return nil, nil, ErrInvalidAdminInput
		}
	}

	if _, err := tx.Exec(ctx, `DELETE FROM user_roles WHERE user_id = $1`, userID); err != nil {
		return nil, nil, fmt.Errorf("clear user roles: %w", err)
	}
	if err := assignRolesTx(ctx, tx, userID, adminID, req.Roles, verified); err != nil {
		return nil, nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE users SET updated_at = NOW() WHERE id = $1`, userID); err != nil {
		return nil, nil, fmt.Errorf("touch user updated_at: %w", err)
	}
	u, err := loadAdminUserTx(ctx, tx, userID)
	if err != nil {
		return nil, nil, err
	}
	return u, prevRoles, nil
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
		       ),
		       COALESCE(pp.pharmacy_id, dc.clinic_id),
		       COALESCE(org.name, ''),
		       COALESCE(dp.license_number, ''),
		       COALESCE(dp.specialization, ''),
		       COALESCE(pp.specialist_cert_number, '')
		FROM users u
		LEFT JOIN doctor_profiles dp ON dp.user_id = u.id
		LEFT JOIN LATERAL (
			SELECT clinic_id FROM doctor_clinics
			WHERE doctor_id = u.id
			ORDER BY is_primary DESC, created_at ASC
			LIMIT 1
		) dc ON true
		LEFT JOIN pharmacist_profiles pp ON pp.user_id = u.id
		LEFT JOIN organizations org ON org.id = COALESCE(pp.pharmacy_id, dc.clinic_id)
		WHERE u.id = $1
	`, userID).Scan(
		&u.ID, &u.IIN, &u.Phone, &u.Email,
		&u.FirstName, &u.LastName, &u.MiddleName,
		&u.IsActive, &u.CreatedAt, &u.UpdatedAt,
		&u.Roles,
		&u.OrganizationID, &u.OrganizationName,
		&u.LicenseNumber, &u.Specialization, &u.SpecialistCertNumber,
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
		INSERT INTO medicines (id, inn_name_ru, inn_name_kz, inn_name_en, atc_code, is_prescription_required, is_antibiotic, is_narcotic, is_active)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, true)
	`, medID, req.INNNameRU, req.INNNameKZ, req.INNNameEN, nullStr(req.ATCCode), rxReq, req.IsAntibiotic, req.IsNarcotic); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, ErrDuplicateMedication
		}
		return nil, fmt.Errorf("insert medicine: %w", err)
	}

	if err := insertMedicationFormsTx(ctx, tx, medID, req.Forms); err != nil {
		return nil, err
	}
	return loadMedicationTx(ctx, tx, medID)
}

// UpdateMedicationTx updates INN medicine metadata, locks INN renaming when referenced by signed prescriptions (B-25),
// and supports editing/hiding existing forms and adding brands to them (B-27).
func (r *PGRepository) UpdateMedicationTx(ctx context.Context, tx pgx.Tx, medID uuid.UUID, req UpdateMedicationRequest) (*MedicationDTO, error) {
	var curRU, curKZ, curEN string
	if err := tx.QueryRow(ctx, `
		SELECT inn_name_ru, inn_name_kz, inn_name_en FROM medicines WHERE id = $1 FOR UPDATE
	`, medID).Scan(&curRU, &curKZ, &curEN); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrMedicationNotFound
		}
		return nil, fmt.Errorf("lock medicine: %w", err)
	}

	renamingINN := (req.INNNameRU != nil && *req.INNNameRU != curRU) ||
		(req.INNNameKZ != nil && *req.INNNameKZ != curKZ) ||
		(req.INNNameEN != nil && *req.INNNameEN != curEN)
	if renamingINN {
		var referenced bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1
				FROM prescription_items pi
				JOIN medicine_forms mf ON mf.id = pi.medicine_form_id
				JOIN prescriptions p ON p.id = pi.prescription_id
				WHERE mf.medicine_id = $1 AND p.status <> 'draft'
			)
		`, medID).Scan(&referenced); err != nil {
			return nil, fmt.Errorf("check medicine references: %w", err)
		}
		if referenced {
			return nil, ErrMedicationReferenced
		}
	}

	if _, err := tx.Exec(ctx, `
		UPDATE medicines
		SET inn_name_ru = COALESCE($2, inn_name_ru),
		    inn_name_kz = COALESCE($3, inn_name_kz),
		    inn_name_en = COALESCE($4, inn_name_en),
		    atc_code = COALESCE($5, atc_code),
		    is_prescription_required = COALESCE($6, is_prescription_required),
		    is_antibiotic = COALESCE($7, is_antibiotic),
		    is_narcotic = COALESCE($8, is_narcotic),
		    is_active = COALESCE($9, is_active)
		WHERE id = $1
	`, medID, req.INNNameRU, req.INNNameKZ, req.INNNameEN, req.ATCCode, req.IsPrescriptionRequired, req.IsAntibiotic, req.IsNarcotic, req.IsActive); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, ErrDuplicateMedication
		}
		return nil, fmt.Errorf("update medicine: %w", err)
	}

	if err := insertMedicationFormsTx(ctx, tx, medID, req.AddForms); err != nil {
		return nil, err
	}
	if err := updateMedicationFormsTx(ctx, tx, medID, req.UpdateForms); err != nil {
		return nil, err
	}
	return loadMedicationTx(ctx, tx, medID)
}

func updateMedicationFormsTx(ctx context.Context, tx pgx.Tx, medID uuid.UUID, forms []UpdateMedicationFormInput) error {
	for _, f := range forms {
		tag, err := tx.Exec(ctx, `
			UPDATE medicine_forms
			SET form_type = COALESCE($3, form_type),
			    dosage_value = COALESCE($4, dosage_value),
			    dosage_unit = COALESCE($5, dosage_unit),
			    package_quantity = COALESCE($6, package_quantity),
			    is_active = COALESCE($7, is_active)
			WHERE id = $1 AND medicine_id = $2
		`, f.ID, medID, f.FormType, f.DosageValue, f.DosageUnit, f.PackageQuantity, f.IsActive)
		if err != nil {
			return fmt.Errorf("update medicine form: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return ErrMedicationFormNotFound
		}
		for _, b := range f.AddBrands {
			if _, err := tx.Exec(ctx, `
				INSERT INTO medicine_brands (id, medicine_form_id, trade_name, manufacturer, country, reg_number)
				VALUES ($1, $2, $3, $4, $5, $6)
			`, uuid.New(), f.ID, b.TradeName, b.Manufacturer, b.Country, b.RegNumber); err != nil {
				return fmt.Errorf("insert medicine brand: %w", err)
			}
		}
	}
	return nil
}

func insertMedicationFormsTx(ctx context.Context, tx pgx.Tx, medID uuid.UUID, forms []MedicationFormInput) error {
	for _, f := range forms {
		formID := uuid.New()
		if _, err := tx.Exec(ctx, `
			INSERT INTO medicine_forms (id, medicine_id, form_type, dosage_value, dosage_unit, package_quantity, is_active)
			VALUES ($1, $2, $3, $4, $5, $6, true)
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
		       is_prescription_required, is_antibiotic, is_narcotic, is_active, created_at
		FROM medicines
		WHERE id = $1
	`, medID).Scan(
		&m.ID, &m.INNNameRU, &m.INNNameKZ, &m.INNNameEN, &m.ATCCode,
		&m.IsPrescriptionRequired, &m.IsAntibiotic, &m.IsNarcotic, &m.IsActive, &m.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrMedicationNotFound
		}
		return nil, fmt.Errorf("load medication: %w", err)
	}

	formRows, err := tx.Query(ctx, `
		SELECT id, form_type, dosage_value::float8, dosage_unit, package_quantity, is_active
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
		if err := formRows.Scan(&f.ID, &f.FormType, &f.DosageValue, &f.DosageUnit, &f.PackageQuantity, &f.IsActive); err != nil {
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
