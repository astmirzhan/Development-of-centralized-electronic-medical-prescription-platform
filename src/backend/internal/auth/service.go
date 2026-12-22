package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"log/slog"
	"math/big"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/xjam-byte/erx-platform/backend/internal/audit"
	"github.com/xjam-byte/erx-platform/backend/internal/pki"
	"golang.org/x/crypto/bcrypt"
)

const (
	otpTTL            = 5 * time.Minute
	otpMaxAttempts    = 5
	otpResendCooldown = 60 * time.Second

	edsChallengeTTL      = 2 * time.Minute
	edsChallengeMaxAlive = 10000
)

type otpChallenge struct {
	UserID    uuid.UUID
	CodeHash  string
	IssuedAt  time.Time
	ExpiresAt time.Time
	Attempts  int
}

// Service implements password, EDS, and OTP login flows plus refresh/logout/profile.
type Service struct {
	repo        Repository
	jwtSvc      *JWTService
	verifier    pki.Verifier
	auditLogger *audit.PGLogger
	logger      *slog.Logger
	appEnv      string
	smsProvider string

	otpMu    sync.Mutex
	otpStore map[string]*otpChallenge

	edsMu         sync.Mutex
	edsChallenges map[string]time.Time

	nowFn func() time.Time
}

// NewService constructs an authentication Service.
func NewService(
	repo Repository,
	jwtSvc *JWTService,
	verifier pki.Verifier,
	auditLogger *audit.PGLogger,
	appEnv string,
	smsProvider string,
	logger *slog.Logger,
) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{
		repo:          repo,
		jwtSvc:        jwtSvc,
		verifier:      verifier,
		auditLogger:   auditLogger,
		logger:        logger,
		appEnv:        strings.ToLower(strings.TrimSpace(appEnv)),
		smsProvider:   strings.ToLower(strings.TrimSpace(smsProvider)),
		otpStore:      make(map[string]*otpChallenge),
		edsChallenges: make(map[string]time.Time),
		nowFn:         func() time.Time { return time.Now().UTC() },
	}
}

// LoginPassword authenticates a user with 12-digit IIN and bcrypt password.
func (s *Service) LoginPassword(ctx context.Context, req LoginPasswordRequest, ip, ua string) (*TokenPairResponse, error) {
	iin := strings.TrimSpace(req.IIN)
	if !IsValidIIN(iin) {
		return nil, ErrInvalidIIN
	}
	if strings.TrimSpace(req.Password) == "" {
		return nil, ErrInvalidCredentials
	}

	acc, err := s.repo.FindByIIN(ctx, iin)
	if err != nil {
		s.recordAuthAudit(ctx, nil, "auth:login_failed", map[string]any{"iin": iin, "reason": "not_found"}, ip, ua)
		return nil, ErrInvalidCredentials
	}
	if !acc.IsActive {
		s.recordAuthAudit(ctx, &acc.ID, "auth:login_failed", map[string]any{"iin": iin, "reason": "inactive"}, ip, ua)
		return nil, ErrAccountInactive
	}
	if acc.PasswordHash == "" || bcrypt.CompareHashAndPassword([]byte(acc.PasswordHash), []byte(req.Password)) != nil {
		s.recordAuthAudit(ctx, &acc.ID, "auth:login_failed", map[string]any{"iin": iin, "reason": "bad_password"}, ip, ua)
		return nil, ErrInvalidCredentials
	}
	if len(acc.Roles) == 0 {
		return nil, ErrAccountNotVerified
	}

	return s.issueTokenPair(ctx, acc, "auth:login", req.DeviceInfo, ip, ua)
}

// LoginEDS authenticates a verified doctor or pharmacist via NCA RK CMS signature verification.
func (s *Service) LoginEDS(ctx context.Context, req LoginEDSRequest, ip, ua string) (*TokenPairResponse, error) {
	iin := strings.TrimSpace(req.IIN)
	if !IsValidIIN(iin) {
		return nil, ErrInvalidIIN
	}
	challenge := strings.TrimSpace(req.Challenge)
	if challenge == "" {
		return nil, ErrChallengeInvalid
	}
	if s.verifier == nil {
		return nil, pki.ErrVerifierUnavailable
	}
	if !s.consumeEDSChallenge(challenge) {
		s.recordAuthAudit(ctx, nil, "auth:login_eds_failed", map[string]any{"iin": iin, "reason": "challenge_not_issued"}, ip, ua)
		return nil, ErrChallengeNotIssued
	}

	verified, err := s.verifier.VerifyCMS(ctx, req.CMSSignature, []byte(challenge), iin)
	if err != nil {
		s.recordAuthAudit(ctx, nil, "auth:login_eds_failed", map[string]any{"iin": iin, "reason": err.Error()}, ip, ua)
		return nil, err
	}

	acc, err := s.repo.FindByIIN(ctx, verified.SignerIIN)
	if err != nil {
		return nil, ErrInvalidCredentials
	}
	if !acc.IsActive {
		return nil, ErrAccountInactive
	}

	isDoctor := slices.Contains(acc.Roles, RoleDoctor)
	isPharmacist := slices.Contains(acc.Roles, RolePharmacist)
	if !isDoctor && !isPharmacist {
		return nil, ErrForbiddenRole
	}
	if (isDoctor && !acc.DoctorVerified) || (isPharmacist && !acc.PharmacistVerified) {
		return nil, ErrAccountNotVerified
	}

	return s.issueTokenPair(ctx, acc, "auth:login_eds", req.DeviceInfo, ip, ua)
}

// IssueEDSChallenge returns a single-use nonce that the client must sign for LoginEDS.
func (s *Service) IssueEDSChallenge() (*EDSChallengeResponse, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return nil, fmt.Errorf("generate eds challenge: %w", err)
	}
	challenge := "erx-login:" + hex.EncodeToString(buf)
	now := s.nowFn()
	expiresAt := now.Add(edsChallengeTTL)

	s.edsMu.Lock()
	defer s.edsMu.Unlock()
	for c, exp := range s.edsChallenges {
		if !exp.After(now) {
			delete(s.edsChallenges, c)
		}
	}
	if len(s.edsChallenges) >= edsChallengeMaxAlive {
		return nil, ErrTooManyChallenges
	}
	s.edsChallenges[challenge] = expiresAt

	return &EDSChallengeResponse{
		Challenge:        challenge,
		ExpiresAt:        expiresAt,
		ExpiresInSeconds: int(edsChallengeTTL.Seconds()),
	}, nil
}

func (s *Service) consumeEDSChallenge(challenge string) bool {
	s.edsMu.Lock()
	defer s.edsMu.Unlock()
	exp, ok := s.edsChallenges[challenge]
	if !ok {
		return false
	}
	delete(s.edsChallenges, challenge)
	return exp.After(s.nowFn())
}

// RequestOTP generates a 6-digit SMS code for a patient account and records it in notifications.
func (s *Service) RequestOTP(ctx context.Context, req OTPRequestInput) (*OTPRequestResponse, error) {
	phone := normalizePhone(req.Phone)
	if phone == "" {
		return nil, ErrInvalidPhone
	}

	acc, err := s.repo.FindByPhone(ctx, phone)
	if err != nil {
		return nil, ErrInvalidCredentials
	}
	if !acc.IsActive {
		return nil, ErrAccountInactive
	}
	if !slices.Contains(acc.Roles, RolePatient) {
		return nil, ErrForbiddenRole
	}

	code, err := generateNumericOTP(6)
	if err != nil {
		return nil, err
	}
	now := s.nowFn()
	expiresAt := now.Add(otpTTL)

	s.otpMu.Lock()
	if prev, ok := s.otpStore[phone]; ok && prev.ExpiresAt.After(now) {
		if prev.Attempts >= otpMaxAttempts {
			s.otpMu.Unlock()
			return nil, ErrOTPTooManyAttempts
		}
		if now.Before(prev.IssuedAt.Add(otpResendCooldown)) {
			s.otpMu.Unlock()
			return nil, ErrOTPResendTooSoon
		}
	}
	s.otpStore[phone] = &otpChallenge{
		UserID:    acc.ID,
		CodeHash:  hashOTP(phone, code),
		IssuedAt:  now,
		ExpiresAt: expiresAt,
	}
	s.otpMu.Unlock()

	shownCode := "******"
	if s.debugOTPEnabled() {
		shownCode = code
	}
	smsText := fmt.Sprintf("eRx verification code: %s (valid for 5 minutes)", shownCode)
	if err := s.repo.InsertSMSNotification(ctx, acc.ID, phone, smsText, "sent"); err != nil {
		return nil, err
	}
	s.logger.Info("otp_sms_dispatched", "provider", s.smsProvider, "user_id", acc.ID, "phone", phone)

	resp := &OTPRequestResponse{
		Message:          "OTP sent",
		ExpiresAt:        expiresAt,
		ExpiresInSeconds: int(otpTTL.Seconds()),
	}
	if s.debugOTPEnabled() {
		resp.DebugCode = code
	}
	return resp, nil
}

func (s *Service) debugOTPEnabled() bool {
	return s.smsProvider == "console" && (s.appEnv == "development" || s.appEnv == "test" || s.appEnv == "")
}

// VerifyOTP validates the patient's OTP code and issues a JWT + refresh token pair.
func (s *Service) VerifyOTP(ctx context.Context, req OTPVerifyRequest, ip, ua string) (*TokenPairResponse, error) {
	phone := normalizePhone(req.Phone)
	code := strings.TrimSpace(req.Code)
	if phone == "" || code == "" {
		return nil, ErrOTPInvalid
	}

	now := s.nowFn()
	s.otpMu.Lock()
	ch, exists := s.otpStore[phone]
	if !exists || !ch.ExpiresAt.After(now) {
		delete(s.otpStore, phone)
		s.otpMu.Unlock()
		return nil, ErrOTPNotFoundOrExpired
	}
	if ch.Attempts >= otpMaxAttempts {
		s.otpMu.Unlock()
		return nil, ErrOTPTooManyAttempts
	}

	expected := hashOTP(phone, code)
	if subtle.ConstantTimeCompare([]byte(ch.CodeHash), []byte(expected)) != 1 {
		ch.Attempts++
		exceeded := ch.Attempts >= otpMaxAttempts
		s.otpMu.Unlock()
		if exceeded {
			return nil, ErrOTPTooManyAttempts
		}
		return nil, ErrOTPInvalid
	}
	userID := ch.UserID
	delete(s.otpStore, phone)
	s.otpMu.Unlock()

	acc, err := s.repo.FindByID(ctx, userID)
	if err != nil {
		return nil, ErrInvalidCredentials
	}
	if !acc.IsActive {
		return nil, ErrAccountInactive
	}

	return s.issueTokenPair(ctx, acc, "auth:login_otp", req.DeviceInfo, ip, ua)
}

// Refresh rotates a valid refresh token and issues a fresh access+refresh pair.
func (s *Service) Refresh(ctx context.Context, req RefreshRequest, ip, ua string) (*TokenPairResponse, error) {
	if strings.TrimSpace(req.RefreshToken) == "" {
		return nil, ErrRefreshTokenInvalid
	}
	oldHash := HashRefreshToken(req.RefreshToken)
	newRaw, newHash, err := s.jwtSvc.GenerateRefreshToken()
	if err != nil {
		return nil, err
	}

	newExp := s.nowFn().Add(s.jwtSvc.RefreshTTL())
	userID, err := s.repo.RotateRefreshToken(ctx, oldHash, newHash, req.DeviceInfo, ip, newExp)
	if err != nil {
		return nil, err
	}

	acc, err := s.repo.FindByID(ctx, userID)
	if err != nil {
		return nil, ErrInvalidCredentials
	}
	if !acc.IsActive || len(acc.Roles) == 0 {
		return nil, ErrAccountInactive
	}

	actor := ActorContext{
		UserID: acc.ID,
		IIN:    acc.IIN,
		Role:   acc.Roles[0],
		Roles:  acc.Roles,
	}
	accessToken, err := s.jwtSvc.IssueAccessToken(actor)
	if err != nil {
		return nil, err
	}

	s.recordAuthAudit(ctx, &acc.ID, "auth:refresh", map[string]any{"iin": acc.IIN}, ip, ua)

	return &TokenPairResponse{
		AccessToken:  accessToken,
		RefreshToken: newRaw,
		TokenType:    "Bearer",
		ExpiresIn:    int(s.jwtSvc.AccessTTL().Seconds()),
		User:         toUserProfileDTO(acc),
	}, nil
}

// Logout revokes the caller's refresh token and records an audit event.
func (s *Service) Logout(ctx context.Context, req LogoutRequest, actor ActorContext, ip, ua string) error {
	if strings.TrimSpace(req.RefreshToken) == "" {
		return ErrRefreshTokenInvalid
	}
	if err := s.repo.RevokeRefreshToken(ctx, HashRefreshToken(req.RefreshToken), actor.UserID); err != nil {
		return err
	}
	actorID := actor.UserID
	s.recordAuthAudit(ctx, &actorID, "auth:logout", map[string]any{"iin": actor.IIN}, ip, ua)
	return nil
}

// Me returns the profile of the currently authenticated user.
func (s *Service) Me(ctx context.Context, actor ActorContext) (*UserProfileDTO, error) {
	acc, err := s.repo.FindByID(ctx, actor.UserID)
	if err != nil {
		return nil, err
	}
	dto := toUserProfileDTO(acc)
	return &dto, nil
}

func (s *Service) issueTokenPair(ctx context.Context, acc *UserAccount, auditAction, deviceInfo, ip, ua string) (*TokenPairResponse, error) {
	if len(acc.Roles) == 0 {
		return nil, ErrAccountNotVerified
	}
	actor := ActorContext{
		UserID: acc.ID,
		IIN:    acc.IIN,
		Role:   acc.Roles[0],
		Roles:  acc.Roles,
	}
	accessToken, err := s.jwtSvc.IssueAccessToken(actor)
	if err != nil {
		return nil, err
	}
	rawRefresh, refreshHash, err := s.jwtSvc.GenerateRefreshToken()
	if err != nil {
		return nil, err
	}
	if err := s.repo.SaveRefreshToken(ctx, acc.ID, refreshHash, deviceInfo, ip, s.nowFn().Add(s.jwtSvc.RefreshTTL())); err != nil {
		return nil, err
	}

	s.recordAuthAudit(ctx, &acc.ID, auditAction, map[string]any{"iin": acc.IIN, "roles": acc.Roles}, ip, ua)

	return &TokenPairResponse{
		AccessToken:  accessToken,
		RefreshToken: rawRefresh,
		TokenType:    "Bearer",
		ExpiresIn:    int(s.jwtSvc.AccessTTL().Seconds()),
		User:         toUserProfileDTO(acc),
	}, nil
}

func (s *Service) recordAuthAudit(ctx context.Context, actorID *uuid.UUID, action string, payload map[string]any, ip, ua string) {
	if s.auditLogger == nil {
		return
	}
	if err := s.auditLogger.Record(ctx, nil, audit.Entry{
		ActorID:    actorID,
		Action:     action,
		EntityType: "user",
		EntityID:   actorID,
		Payload:    payload,
		IPAddress:  ip,
		UserAgent:  ua,
	}); err != nil {
		s.logger.Warn("failed to record auth audit event", "action", action, "error", err)
	}
}

func toUserProfileDTO(acc *UserAccount) UserProfileDTO {
	return UserProfileDTO{
		ID:             acc.ID,
		IIN:            acc.IIN,
		Phone:          acc.Phone,
		Email:          acc.Email,
		FirstName:      acc.FirstName,
		LastName:       acc.LastName,
		MiddleName:     acc.MiddleName,
		Roles:          acc.Roles,
		IsActive:       acc.IsActive,
		OrganizationID: acc.OrganizationID,
	}
}

// IsValidIIN validates that iin consists of exactly 12 ASCII digits.
func IsValidIIN(iin string) bool {
	if len(iin) != 12 {
		return false
	}
	for i := 0; i < 12; i++ {
		if iin[i] < '0' || iin[i] > '9' {
			return false
		}
	}
	return true
}

func normalizePhone(raw string) string {
	return strings.TrimSpace(raw)
}

func generateNumericOTP(digits int) (string, error) {
	var b strings.Builder
	b.Grow(digits)
	ten := big.NewInt(10)
	for i := 0; i < digits; i++ {
		n, err := rand.Int(rand.Reader, ten)
		if err != nil {
			return "", fmt.Errorf("generate otp digit: %w", err)
		}
		b.WriteByte(byte('0' + n.Int64()))
	}
	return b.String(), nil
}

func hashOTP(phone, code string) string {
	sum := sha256.Sum256([]byte(phone + ":" + code))
	return hex.EncodeToString(sum[:])
}
