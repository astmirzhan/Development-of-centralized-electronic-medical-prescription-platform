package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/xjam-byte/erx-platform/backend/internal/audit"
)

// TokenClaims represents verified HS256 JWT claims for an authenticated actor.
type TokenClaims struct {
	Sub    string   `json:"sub"`
	UserID string   `json:"user_id,omitempty"`
	IIN    string   `json:"iin"`
	Role   string   `json:"role"`
	Roles  []string `json:"roles,omitempty"`
	JTI    string   `json:"jti,omitempty"`
	Iat    int64    `json:"iat"`
	Nbf    int64    `json:"nbf,omitempty"`
	Exp    int64    `json:"exp"`
}

// ErrInvalidToken indicates a malformed, expired, or unverified JWT access token.
var ErrInvalidToken = errors.New("invalid or expired access token")

type jwtHeader struct {
	Alg string `json:"alg"`
	Typ string `json:"typ"`
}

// JWTService issues and validates HS256 access tokens and opaque refresh tokens.
type JWTService struct {
	signingKey string
	accessTTL  time.Duration
	refreshTTL time.Duration
	nowFn      func() time.Time
}

// NewJWTService constructs a JWTService configured with TTLs from config.
func NewJWTService(signingKey string, accessTTL, refreshTTL time.Duration) *JWTService {
	if accessTTL <= 0 {
		accessTTL = 15 * time.Minute
	}
	if refreshTTL <= 0 {
		refreshTTL = 720 * time.Hour
	}
	return &JWTService{
		signingKey: signingKey,
		accessTTL:  accessTTL,
		refreshTTL: refreshTTL,
		nowFn:      func() time.Time { return time.Now().UTC() },
	}
}

// AccessTTL returns the configured access token lifetime.
func (s *JWTService) AccessTTL() time.Duration {
	return s.accessTTL
}

// RefreshTTL returns the configured refresh token lifetime.
func (s *JWTService) RefreshTTL() time.Duration {
	return s.refreshTTL
}

// IssueAccessToken signs an HS256 JWT for actor using the service's configured signing key and TTL.
func (s *JWTService) IssueAccessToken(actor ActorContext) (string, error) {
	return SignAccessToken(s.signingKey, actor, s.accessTTL)
}

// ParseAccessToken verifies an HS256 JWT using the service's signing key and current clock.
func (s *JWTService) ParseAccessToken(rawToken string) (ActorContext, error) {
	return ParseAccessToken(s.signingKey, rawToken, s.nowFn())
}

// GenerateRefreshToken creates a cryptographically random opaque refresh token and its SHA-256 hex hash.
func (s *JWTService) GenerateRefreshToken() (rawToken string, tokenHash string, err error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", "", fmt.Errorf("generate refresh token: %w", err)
	}
	rawToken = "erx_rt_" + base64.RawURLEncoding.EncodeToString(buf)
	return rawToken, HashRefreshToken(rawToken), nil
}

// HashRefreshToken computes the SHA-256 hex hash stored in refresh_tokens.token_hash.
func HashRefreshToken(rawToken string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(rawToken)))
	return hex.EncodeToString(sum[:])
}

// SignAccessToken creates an HS256 JWT encoding actor UserID, IIN, Role, Roles, and JTI.
func SignAccessToken(signingKey string, actor ActorContext, ttl time.Duration) (string, error) {
	if strings.TrimSpace(signingKey) == "" {
		return "", errors.New("jwt signing key is required")
	}
	roles := actor.EffectiveRoles()
	primaryRole := strings.ToLower(strings.TrimSpace(actor.Role))
	if primaryRole == "" && len(roles) > 0 {
		primaryRole = roles[0]
	}
	if actor.UserID == uuid.Nil || strings.TrimSpace(actor.IIN) == "" || primaryRole == "" {
		return "", errors.New("actor user_id, iin, and role are required")
	}
	if ttl <= 0 {
		return "", errors.New("token ttl must be positive")
	}

	now := time.Now().UTC()
	hdrJSON, err := json.Marshal(jwtHeader{Alg: "HS256", Typ: "JWT"})
	if err != nil {
		return "", err
	}
	claimsJSON, err := json.Marshal(TokenClaims{
		Sub:    actor.UserID.String(),
		UserID: actor.UserID.String(),
		IIN:    strings.TrimSpace(actor.IIN),
		Role:   primaryRole,
		Roles:  roles,
		JTI:    uuid.NewString(),
		Iat:    now.Unix(),
		Nbf:    now.Unix(),
		Exp:    now.Add(ttl).Unix(),
	})
	if err != nil {
		return "", err
	}

	signingInput := base64.RawURLEncoding.EncodeToString(hdrJSON) + "." + base64.RawURLEncoding.EncodeToString(claimsJSON)
	mac := hmac.New(sha256.New, []byte(signingKey))
	mac.Write([]byte(signingInput))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return signingInput + "." + sig, nil
}

// ParseAccessToken verifies an HS256 JWT and returns the authenticated ActorContext.
func ParseAccessToken(signingKey, rawToken string, now time.Time) (ActorContext, error) {
	if strings.TrimSpace(signingKey) == "" {
		return ActorContext{}, ErrInvalidToken
	}

	parts := strings.Split(strings.TrimSpace(rawToken), ".")
	if len(parts) != 3 {
		return ActorContext{}, ErrInvalidToken
	}

	hdrBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return ActorContext{}, ErrInvalidToken
	}
	var hdr jwtHeader
	if err := json.Unmarshal(hdrBytes, &hdr); err != nil || hdr.Alg != "HS256" || (hdr.Typ != "" && !strings.EqualFold(hdr.Typ, "JWT")) {
		return ActorContext{}, ErrInvalidToken
	}

	signingInput := parts[0] + "." + parts[1]
	sigBytes, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return ActorContext{}, ErrInvalidToken
	}
	mac := hmac.New(sha256.New, []byte(signingKey))
	mac.Write([]byte(signingInput))
	if !hmac.Equal(sigBytes, mac.Sum(nil)) {
		return ActorContext{}, ErrInvalidToken
	}

	claimsBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return ActorContext{}, ErrInvalidToken
	}
	var claims TokenClaims
	if err := json.Unmarshal(claimsBytes, &claims); err != nil {
		return ActorContext{}, ErrInvalidToken
	}

	nowUnix := now.UTC().Unix()
	if claims.Exp <= nowUnix {
		return ActorContext{}, ErrInvalidToken
	}
	if claims.Nbf != 0 && claims.Nbf > nowUnix {
		return ActorContext{}, ErrInvalidToken
	}

	subRaw := strings.TrimSpace(claims.Sub)
	if subRaw == "" {
		subRaw = strings.TrimSpace(claims.UserID)
	}
	userID, err := uuid.Parse(subRaw)
	if err != nil || userID == uuid.Nil {
		return ActorContext{}, ErrInvalidToken
	}
	iin := strings.TrimSpace(claims.IIN)
	role := strings.ToLower(strings.TrimSpace(claims.Role))
	if role == "" && len(claims.Roles) > 0 {
		role = strings.ToLower(strings.TrimSpace(claims.Roles[0]))
	}
	if iin == "" || role == "" {
		return ActorContext{}, ErrInvalidToken
	}

	actor := ActorContext{
		UserID: userID,
		IIN:    iin,
		Role:   role,
		Roles:  claims.Roles,
	}
	actor.Roles = actor.EffectiveRoles()
	return actor, nil
}

// AccountStatusChecker checks live account active status and verified roles in storage
// so deactivation and role revocation take effect immediately (FR-ADM-01 / B-22).
type AccountStatusChecker interface {
	CheckActorStatus(ctx context.Context, userID uuid.UUID) (isActive bool, roles []string, err error)
}

// JWTMiddleware authenticates requests bearing a valid Authorization: Bearer <jwt> header
// and attaches ActorContext to the request context.
func JWTMiddleware(signingKey string) func(http.Handler) http.Handler {
	return JWTMiddlewareWithChecker(signingKey, nil)
}

// JWTMiddlewareWithChecker validates the bearer JWT and, when checker is non-nil,
// verifies live users.is_active and refreshes verified roles from PostgreSQL.
func JWTMiddlewareWithChecker(signingKey string, checker AccountStatusChecker) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authHeader := strings.TrimSpace(r.Header.Get("Authorization"))
			const prefix = "Bearer "
			if len(authHeader) <= len(prefix) || !strings.EqualFold(authHeader[:len(prefix)], prefix) {
				writeAuthError(w, http.StatusUnauthorized, "UNAUTHORIZED", "missing or malformed bearer token")
				return
			}

			rawToken := strings.TrimSpace(authHeader[len(prefix):])
			actor, err := ParseAccessToken(signingKey, rawToken, time.Now().UTC())
			if err != nil {
				writeAuthError(w, http.StatusUnauthorized, "UNAUTHORIZED", "invalid or expired access token")
				return
			}

			if checker != nil {
				isActive, liveRoles, err := checker.CheckActorStatus(r.Context(), actor.UserID)
				if err != nil {
					if errors.Is(err, ErrInvalidCredentials) {
						writeAuthError(w, http.StatusUnauthorized, "UNAUTHORIZED", "account is inactive or access revoked")
						return
					}
					writeAuthError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to verify account status")
					return
				}
				if !isActive || len(liveRoles) == 0 {
					writeAuthError(w, http.StatusUnauthorized, "UNAUTHORIZED", "account is inactive or access revoked")
					return
				}
				actor.Roles = liveRoles
				if !slices.Contains(liveRoles, actor.Role) {
					actor.Role = liveRoles[0]
				}
			}

			next.ServeHTTP(w, r.WithContext(WithActor(r.Context(), actor)))
		})
	}
}

// RequireAuth is an alias for JWTMiddleware matching route-guard naming conventions.
func RequireAuth(signingKey string) func(http.Handler) http.Handler {
	return JWTMiddleware(signingKey)
}

// RequireAuthWithChecker enforces bearer JWT authentication plus live DB status/role checks.
func RequireAuthWithChecker(signingKey string, checker AccountStatusChecker) func(http.Handler) http.Handler {
	return JWTMiddlewareWithChecker(signingKey, checker)
}

// RequireRole enforces that the authenticated actor holds one of the allowed roles.
func RequireRole(roles ...string) func(http.Handler) http.Handler {
	return RequireRoles(nil, roles...)
}

// RequireRoles enforces RBAC against ActorContext roles and writes an auth:forbidden
// audit log entry when auditLogger is provided.
func RequireRoles(auditLogger *audit.PGLogger, roles ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			actor, ok := ActorFromContext(r.Context())
			if !ok {
				writeAuthError(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated actor context is required")
				return
			}
			for _, allowed := range roles {
				if actor.HasRole(allowed) {
					next.ServeHTTP(w, r)
					return
				}
			}
			if auditLogger != nil {
				actorID := actor.UserID
				_ = auditLogger.Record(r.Context(), nil, audit.Entry{
					ActorID:    &actorID,
					Action:     "auth:forbidden",
					EntityType: "http_route",
					Payload: map[string]any{
						"method":         r.Method,
						"path":           r.URL.Path,
						"actor_role":     actor.Role,
						"actor_roles":    actor.EffectiveRoles(),
						"required_roles": roles,
					},
					IPAddress: ClientIP(r),
					UserAgent: r.UserAgent(),
				})
			}
			writeAuthError(w, http.StatusForbidden, "FORBIDDEN", fmt.Sprintf("role %q is not permitted for this endpoint", actor.Role))
		})
	}
}

func writeAuthError(w http.ResponseWriter, status int, code, detail string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status": status,
		"code":   code,
		"title":  http.StatusText(status),
		"detail": detail,
		"error": map[string]string{
			"code":    code,
			"message": detail,
		},
	})
}
