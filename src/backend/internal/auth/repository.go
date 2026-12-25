package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/xjam-byte/erx-platform/backend/internal/database"
)

// Repository manages user lookups, refresh token rotation, and SMS notifications in PostgreSQL.
type Repository interface {
	FindByIIN(ctx context.Context, iin string) (*UserAccount, error)
	FindByPhone(ctx context.Context, phone string) (*UserAccount, error)
	FindByID(ctx context.Context, id uuid.UUID) (*UserAccount, error)
	SaveRefreshToken(ctx context.Context, userID uuid.UUID, tokenHash, deviceInfo, ipAddress string, expiresAt time.Time) error
	RotateRefreshToken(ctx context.Context, oldHash, newHash, deviceInfo, ipAddress string, newExpiresAt time.Time) (uuid.UUID, error)
	RevokeRefreshToken(ctx context.Context, tokenHash string, userID uuid.UUID) error
	InsertSMSNotification(ctx context.Context, userID uuid.UUID, recipient, message, status string) error
}

// PGRepository implements Repository against PostgreSQL 16.
type PGRepository struct {
	pool *pgxpool.Pool
}

// NewPGRepository creates a PostgreSQL authentication repository.
func NewPGRepository(pool *pgxpool.Pool) *PGRepository {
	return &PGRepository{pool: pool}
}

// FindByIIN fetches a user account, its verified roles, and clinician profile verification flags by 12-digit IIN.
func (r *PGRepository) FindByIIN(ctx context.Context, iin string) (*UserAccount, error) {
	return r.findOne(ctx, `u.iin = $1`, iin)
}

// FindByPhone fetches a user account by phone number.
func (r *PGRepository) FindByPhone(ctx context.Context, phone string) (*UserAccount, error) {
	return r.findOne(ctx, `u.phone = $1`, phone)
}

// FindByID fetches a user account by primary key UUID.
func (r *PGRepository) FindByID(ctx context.Context, id uuid.UUID) (*UserAccount, error) {
	return r.findOne(ctx, `u.id = $1`, id)
}

// CheckActorStatus returns a user's live is_active flag and verified role names in one query.
func (r *PGRepository) CheckActorStatus(ctx context.Context, userID uuid.UUID) (bool, []string, error) {
	var (
		isActive bool
		roles    []string
	)
	err := r.pool.QueryRow(ctx, `
		SELECT
			u.is_active,
			COALESCE(
				(SELECT ARRAY_AGG(ro.name ORDER BY ro.id ASC)
				 FROM user_roles ur
				 JOIN roles ro ON ro.id = ur.role_id
				 WHERE ur.user_id = u.id AND ur.is_verified = true),
				ARRAY[]::text[]
			)
		FROM users u
		WHERE u.id = $1
	`, userID).Scan(&isActive, &roles)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil, ErrInvalidCredentials
		}
		return false, nil, fmt.Errorf("check actor status: %w", err)
	}
	return isActive, roles, nil
}

func (r *PGRepository) findOne(ctx context.Context, whereClause string, arg any) (*UserAccount, error) {
	var (
		acc                UserAccount
		orgID              *uuid.UUID
		doctorVerified     *bool
		pharmacistVerified *bool
	)

	err := r.pool.QueryRow(ctx, `
		SELECT
			u.id,
			u.iin,
			u.phone,
			COALESCE(u.email, ''),
			COALESCE(u.password_hash, ''),
			u.first_name,
			u.last_name,
			COALESCE(u.middle_name, ''),
			u.is_active,
			dp.is_verified,
			pp.is_verified,
			COALESCE(pp.pharmacy_id, (
				SELECT dc.clinic_id FROM doctor_clinics dc
				WHERE dc.doctor_id = u.id
				ORDER BY dc.is_primary DESC, dc.created_at ASC
				LIMIT 1
			)) AS org_id
		FROM users u
		LEFT JOIN doctor_profiles dp ON dp.user_id = u.id
		LEFT JOIN pharmacist_profiles pp ON pp.user_id = u.id
		WHERE `+whereClause, arg).Scan(
		&acc.ID,
		&acc.IIN,
		&acc.Phone,
		&acc.Email,
		&acc.PasswordHash,
		&acc.FirstName,
		&acc.LastName,
		&acc.MiddleName,
		&acc.IsActive,
		&doctorVerified,
		&pharmacistVerified,
		&orgID,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrInvalidCredentials
		}
		return nil, fmt.Errorf("query user account: %w", err)
	}

	if doctorVerified != nil {
		acc.DoctorVerified = *doctorVerified
	}
	if pharmacistVerified != nil {
		acc.PharmacistVerified = *pharmacistVerified
	}
	acc.OrganizationID = orgID

	rows, err := r.pool.Query(ctx, `
		SELECT r.name
		FROM user_roles ur
		JOIN roles r ON r.id = ur.role_id
		WHERE ur.user_id = $1 AND ur.is_verified = true
		ORDER BY r.id ASC
	`, acc.ID)
	if err != nil {
		return nil, fmt.Errorf("query user roles: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var roleName string
		if err := rows.Scan(&roleName); err != nil {
			return nil, fmt.Errorf("scan user role: %w", err)
		}
		acc.Roles = append(acc.Roles, roleName)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate user roles: %w", err)
	}

	return &acc, nil
}

// SaveRefreshToken inserts a hashed refresh token into refresh_tokens.
func (r *PGRepository) SaveRefreshToken(ctx context.Context, userID uuid.UUID, tokenHash, deviceInfo, ipAddress string, expiresAt time.Time) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO refresh_tokens (user_id, token_hash, device_info, ip_address, expires_at)
		VALUES ($1, $2, $3, $4, $5)
	`, userID, tokenHash, nullIfEmpty(deviceInfo), nullIfEmpty(ipAddress), expiresAt.UTC())
	if err != nil {
		return fmt.Errorf("insert refresh token: %w", err)
	}
	return nil
}

// RotateRefreshToken atomically verifies oldHash (unrevoked & unexpired), revokes it,
// and inserts newHash inside a single PostgreSQL transaction using FOR UPDATE locking.
func (r *PGRepository) RotateRefreshToken(ctx context.Context, oldHash, newHash, deviceInfo, ipAddress string, newExpiresAt time.Time) (uuid.UUID, error) {
	var userID uuid.UUID
	err := database.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		var (
			tokenID   uuid.UUID
			expiresAt time.Time
			revokedAt *time.Time
		)
		err := tx.QueryRow(ctx, `
			SELECT id, user_id, expires_at, revoked_at
			FROM refresh_tokens
			WHERE token_hash = $1
			FOR UPDATE
		`, oldHash).Scan(&tokenID, &userID, &expiresAt, &revokedAt)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrRefreshTokenInvalid
			}
			return fmt.Errorf("lock refresh token: %w", err)
		}

		if revokedAt != nil || !expiresAt.After(time.Now().UTC()) {
			return ErrRefreshTokenInvalid
		}

		if _, err := tx.Exec(ctx, `
			UPDATE refresh_tokens
			SET revoked_at = NOW()
			WHERE id = $1
		`, tokenID); err != nil {
			return fmt.Errorf("revoke rotated refresh token: %w", err)
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO refresh_tokens (user_id, token_hash, device_info, ip_address, expires_at)
			VALUES ($1, $2, $3, $4, $5)
		`, userID, newHash, nullIfEmpty(deviceInfo), nullIfEmpty(ipAddress), newExpiresAt.UTC()); err != nil {
			return fmt.Errorf("insert rotated refresh token: %w", err)
		}
		return nil
	})
	if err != nil {
		return uuid.Nil, err
	}
	return userID, nil
}

// RevokeRefreshToken marks the user's refresh token revoked if it is still active.
func (r *PGRepository) RevokeRefreshToken(ctx context.Context, tokenHash string, userID uuid.UUID) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE refresh_tokens
		SET revoked_at = NOW()
		WHERE token_hash = $1 AND user_id = $2 AND revoked_at IS NULL
	`, tokenHash, userID)
	if err != nil {
		return fmt.Errorf("revoke refresh token: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrRefreshTokenInvalid
	}
	return nil
}

// InsertSMSNotification writes an outgoing SMS OTP entry to notifications.
func (r *PGRepository) InsertSMSNotification(ctx context.Context, userID uuid.UUID, recipient, message, status string) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO notifications (user_id, type, recipient, message, status, sent_at)
		VALUES ($1, 'sms'::notification_type_enum, $2, $3, $4, NOW())
	`, userID, recipient, message, status)
	if err != nil {
		return fmt.Errorf("insert sms notification: %w", err)
	}
	return nil
}

func nullIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
