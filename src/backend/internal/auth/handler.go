package auth

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/xjam-byte/erx-platform/backend/internal/pki"
)

// Handler exposes HTTP endpoints for authentication, token lifecycle, and profile retrieval.
type Handler struct {
	service *Service
	logger  *slog.Logger
}

// NewHandler constructs an auth HTTP handler.
func NewHandler(service *Service, logger *slog.Logger) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return &Handler{
		service: service,
		logger:  logger,
	}
}

// RegisterPublicRoutes mounts unauthenticated auth endpoints under /api/v1.
func (h *Handler) RegisterPublicRoutes(r chi.Router) {
	r.Post("/auth/login", h.Login)
	r.Post("/auth/login/eds/challenge", h.EDSChallenge)
	r.Post("/auth/login/eds", h.LoginEDS)
	r.Post("/auth/otp/request", h.RequestOTP)
	r.Post("/auth/otp/verify", h.VerifyOTP)
	r.Post("/auth/refresh", h.Refresh)
}

// RegisterProtectedRoutes mounts JWT-authenticated auth endpoints under /api/v1.
func (h *Handler) RegisterProtectedRoutes(r chi.Router) {
	r.Post("/auth/logout", h.Logout)
	r.Get("/auth/me", h.Me)
}

// Login handles POST /api/v1/auth/login.
func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var req LoginPasswordRequest
	if err := decodeJSONBody(r, &req); err != nil {
		writeAuthError(w, http.StatusBadRequest, "INVALID_JSON", err.Error())
		return
	}

	resp, err := h.service.LoginPassword(r.Context(), req, ClientIP(r), r.UserAgent())
	if err != nil {
		h.writeServiceError(w, "login", err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

// LoginEDS handles POST /api/v1/auth/login/eds.
func (h *Handler) LoginEDS(w http.ResponseWriter, r *http.Request) {
	var req LoginEDSRequest
	if err := decodeJSONBody(r, &req); err != nil {
		writeAuthError(w, http.StatusBadRequest, "INVALID_JSON", err.Error())
		return
	}

	resp, err := h.service.LoginEDS(r.Context(), req, ClientIP(r), r.UserAgent())
	if err != nil {
		h.writeServiceError(w, "login_eds", err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

// EDSChallenge handles POST /api/v1/auth/login/eds/challenge.
func (h *Handler) EDSChallenge(w http.ResponseWriter, r *http.Request) {
	resp, err := h.service.IssueEDSChallenge()
	if err != nil {
		h.writeServiceError(w, "eds_challenge", err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

// RequestOTP handles POST /api/v1/auth/otp/request.
func (h *Handler) RequestOTP(w http.ResponseWriter, r *http.Request) {
	var req OTPRequestInput
	if err := decodeJSONBody(r, &req); err != nil {
		writeAuthError(w, http.StatusBadRequest, "INVALID_JSON", err.Error())
		return
	}

	resp, err := h.service.RequestOTP(r.Context(), req)
	if err != nil {
		h.writeServiceError(w, "otp_request", err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

// VerifyOTP handles POST /api/v1/auth/otp/verify.
func (h *Handler) VerifyOTP(w http.ResponseWriter, r *http.Request) {
	var req OTPVerifyRequest
	if err := decodeJSONBody(r, &req); err != nil {
		writeAuthError(w, http.StatusBadRequest, "INVALID_JSON", err.Error())
		return
	}

	resp, err := h.service.VerifyOTP(r.Context(), req, ClientIP(r), r.UserAgent())
	if err != nil {
		h.writeServiceError(w, "otp_verify", err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

// Refresh handles POST /api/v1/auth/refresh.
func (h *Handler) Refresh(w http.ResponseWriter, r *http.Request) {
	var req RefreshRequest
	if err := decodeJSONBody(r, &req); err != nil {
		writeAuthError(w, http.StatusBadRequest, "INVALID_JSON", err.Error())
		return
	}

	resp, err := h.service.Refresh(r.Context(), req, ClientIP(r), r.UserAgent())
	if err != nil {
		h.writeServiceError(w, "refresh", err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

// Logout handles POST /api/v1/auth/logout.
func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	actor, ok := ActorFromContext(r.Context())
	if !ok {
		writeAuthError(w, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
		return
	}

	var req LogoutRequest
	if err := decodeJSONBody(r, &req); err != nil {
		writeAuthError(w, http.StatusBadRequest, "INVALID_JSON", err.Error())
		return
	}

	if err := h.service.Logout(r.Context(), req, actor, ClientIP(r), r.UserAgent()); err != nil {
		h.writeServiceError(w, "logout", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "logged_out"})
}

// Me handles GET /api/v1/auth/me.
func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	actor, ok := ActorFromContext(r.Context())
	if !ok {
		writeAuthError(w, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
		return
	}

	profile, err := h.service.Me(r.Context(), actor)
	if err != nil {
		h.writeServiceError(w, "me", err)
		return
	}
	writeJSON(w, http.StatusOK, profile)
}

func (h *Handler) writeServiceError(w http.ResponseWriter, op string, err error) {
	switch {
	case errors.Is(err, ErrInvalidIIN),
		errors.Is(err, ErrInvalidPhone),
		errors.Is(err, ErrChallengeInvalid):
		writeAuthError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
	case errors.Is(err, ErrInvalidCredentials),
		errors.Is(err, ErrRefreshTokenInvalid),
		errors.Is(err, ErrOTPInvalid),
		errors.Is(err, ErrOTPNotFoundOrExpired),
		errors.Is(err, ErrChallengeNotIssued):
		writeAuthError(w, http.StatusUnauthorized, "UNAUTHORIZED", err.Error())
	case errors.Is(err, ErrAccountInactive),
		errors.Is(err, ErrAccountNotVerified),
		errors.Is(err, ErrForbiddenRole):
		writeAuthError(w, http.StatusForbidden, "FORBIDDEN", err.Error())
	case errors.Is(err, pki.ErrInvalidSignature),
		errors.Is(err, pki.ErrCertificateRevoked),
		errors.Is(err, pki.ErrSignerIINMismatch),
		errors.Is(err, pki.ErrPayloadMismatch):
		writeAuthError(w, http.StatusUnprocessableEntity, "PKI_VERIFICATION_FAILED", err.Error())
	case errors.Is(err, ErrOTPTooManyAttempts):
		writeAuthError(w, http.StatusTooManyRequests, "OTP_TOO_MANY_ATTEMPTS", err.Error())
	case errors.Is(err, ErrOTPResendTooSoon):
		writeAuthError(w, http.StatusTooManyRequests, "OTP_RESEND_TOO_SOON", err.Error())
	case errors.Is(err, ErrTooManyChallenges):
		writeAuthError(w, http.StatusTooManyRequests, "TOO_MANY_CHALLENGES", err.Error())
	case errors.Is(err, pki.ErrVerifierUnavailable):
		writeAuthError(w, http.StatusServiceUnavailable, "VERIFIER_UNAVAILABLE", err.Error())
	default:
		h.logger.Error("auth handler unexpected error", "op", op, "error", err)
		writeAuthError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "internal server error")
	}
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func decodeJSONBody(r *http.Request, dst any) error {
	if r.Body == nil {
		return errors.New("request body is required")
	}
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return errors.New("invalid JSON request body")
	}
	if dec.More() {
		return errors.New("request body must contain a single JSON object")
	}
	return nil
}

// ClientIP returns the caller's IP address from RemoteAddr without the port.
func ClientIP(r *http.Request) string {
	raw := strings.TrimSpace(r.RemoteAddr)
	if raw == "" {
		return ""
	}
	if host, _, err := net.SplitHostPort(raw); err == nil {
		raw = host
	}
	ip := net.ParseIP(strings.Trim(raw, "[]"))
	if ip == nil {
		return ""
	}
	return ip.String()
}
