package auth

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

// Typed domain errors returned by authentication flows.
var (
	ErrInvalidCredentials   = errors.New("invalid IIN or password")
	ErrAccountInactive      = errors.New("user account is inactive")
	ErrAccountNotVerified   = errors.New("clinician role or profile is not verified")
	ErrInvalidIIN           = errors.New("IIN must be exactly 12 digits")
	ErrInvalidPhone         = errors.New("phone number is required")
	ErrRefreshTokenInvalid  = errors.New("refresh token is invalid, expired, or revoked")
	ErrOTPNotFoundOrExpired = errors.New("OTP code is missing or expired")
	ErrOTPInvalid           = errors.New("invalid OTP code")
	ErrOTPTooManyAttempts   = errors.New("too many invalid OTP attempts; request a new code later")
	ErrChallengeInvalid     = errors.New("EDS login challenge must not be empty")
	ErrChallengeNotIssued   = errors.New("EDS login challenge is unknown, expired, or already used")
	ErrTooManyChallenges    = errors.New("too many pending EDS login challenges; try again later")
	ErrOTPResendTooSoon     = errors.New("OTP was requested recently; wait before requesting a new code")
	ErrForbiddenRole        = errors.New("user role is not authorized for this authentication method")
)

// UserAccount holds identity, role, and profile verification fields loaded from PostgreSQL.
type UserAccount struct {
	ID                 uuid.UUID
	IIN                string
	Phone              string
	Email              string
	PasswordHash       string
	FirstName          string
	LastName           string
	MiddleName         string
	IsActive           bool
	Roles              []string
	DoctorVerified     bool
	PharmacistVerified bool
	OrganizationID     *uuid.UUID
}

// StoredRefreshToken represents a row in refresh_tokens.
type StoredRefreshToken struct {
	ID         uuid.UUID
	UserID     uuid.UUID
	TokenHash  string
	DeviceInfo string
	IPAddress  string
	ExpiresAt  time.Time
	RevokedAt  *time.Time
}

// LoginPasswordRequest authenticates via 12-digit IIN and password.
type LoginPasswordRequest struct {
	IIN        string `json:"iin"`
	Password   string `json:"password"`
	DeviceInfo string `json:"device_info,omitempty"`
}

// LoginEDSRequest authenticates a doctor or pharmacist using an NCA RK CMS signature.
type LoginEDSRequest struct {
	IIN          string `json:"iin"`
	Challenge    string `json:"challenge"`
	CMSSignature string `json:"cms_signature"`
	DeviceInfo   string `json:"device_info,omitempty"`
}

// EDSChallengeResponse carries a server-issued nonce for EDS login.
type EDSChallengeResponse struct {
	Challenge        string    `json:"challenge"`
	ExpiresAt        time.Time `json:"expires_at"`
	ExpiresInSeconds int       `json:"expires_in_seconds"`
}

// OTPRequestInput initiates patient phone OTP delivery.
type OTPRequestInput struct {
	Phone string `json:"phone"`
}

// OTPRequestResponse acknowledges OTP generation (includes debug_code only in local test/dev console mode).
type OTPRequestResponse struct {
	Message          string    `json:"message"`
	ExpiresAt        time.Time `json:"expires_at"`
	ExpiresInSeconds int       `json:"expires_in_seconds"`
	DebugCode        string    `json:"debug_code,omitempty"`
}

// OTPVerifyRequest verifies a patient phone + 6-digit OTP code.
type OTPVerifyRequest struct {
	Phone      string `json:"phone"`
	Code       string `json:"code"`
	DeviceInfo string `json:"device_info,omitempty"`
}

// RefreshRequest exchanges a valid refresh token for a rotated access+refresh pair.
type RefreshRequest struct {
	RefreshToken string `json:"refresh_token"`
	DeviceInfo   string `json:"device_info,omitempty"`
}

// LogoutRequest revokes a refresh token.
type LogoutRequest struct {
	RefreshToken string `json:"refresh_token"`
}

// UserProfileDTO is embedded in auth responses and returned by GET /api/v1/auth/me.
type UserProfileDTO struct {
	ID             uuid.UUID  `json:"id"`
	IIN            string     `json:"iin"`
	Phone          string     `json:"phone"`
	Email          string     `json:"email,omitempty"`
	FirstName      string     `json:"first_name"`
	LastName       string     `json:"last_name"`
	MiddleName     string     `json:"middle_name,omitempty"`
	Roles          []string   `json:"roles"`
	IsActive       bool       `json:"is_active"`
	OrganizationID *uuid.UUID `json:"organization_id,omitempty"`
}

// TokenPairResponse carries issued JWT access + opaque refresh tokens.
type TokenPairResponse struct {
	AccessToken  string         `json:"access_token"`
	RefreshToken string         `json:"refresh_token"`
	TokenType    string         `json:"token_type"`
	ExpiresIn    int            `json:"expires_in"`
	User         UserProfileDTO `json:"user"`
}
